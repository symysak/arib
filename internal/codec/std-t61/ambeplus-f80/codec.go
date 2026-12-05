package ambeplusf80

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/symysak/arib/internal/std-t61/l1"
	t61voice "github.com/symysak/arib/internal/std-t61/voice"
	"github.com/symysak/arib/internal/vocoder/ambe"
	"github.com/symysak/arib/internal/vocoder/ambe2-c"
	"github.com/symysak/arib/internal/voice"
)

const Name = "ambeplus-f80"

const Variant = "f80"

const TCHBits = 256

func init() {
	voice.Register(voice.Codec{
		Name:      Name,
		Desc:      "AMBE+ 2400/1600（TCH 256 を 16×16 で転置して FN ごとに 80 ビットを 2〜3 枚、または 2 枚形。TCH のスクランブルの初期値はビタビの距離から当てる。-codec-opt wc=0..511 で固定）",
		Vocoder:   "AMBE+ 2400/1600",
		Transport: "TCH 256 f80（80 ビット × 2〜3）",
		Ch:        t61voice.TCH,
		Check:     "FEC",
		Available: ambe2c.Available,
		New:       newFromOptions,
	})
	t61voice.TakeFormat2(Name)
}

func newFromOptions(o voice.Options) (voice.Voice, error) {
	wc, hint := -1, -1
	for k, s := range o {
		switch k {
		case "wc":
			n, err := strconv.ParseInt(s, 0, 32)
			if err != nil || n < 0 || n >= l1.A1Patterns {
				return nil, fmt.Errorf("wc は 0..511: %q", s)
			}
			wc = int(n)
		case "hint":
			name, w, ok := strings.Cut(s, ":")
			if n, err := strconv.ParseInt(w, 0, 32); ok && name == Name && err == nil && n >= 0 && n < l1.A1Patterns {
				hint = int(n)
			}
		default:
			return nil, fmt.Errorf("%s に設定 %q はありません（wc）", Name, k)
		}
	}
	return New(wc, hint), nil
}

const (
	decideVotes = 2
	scanEvery   = 5
	maxPending  = 50
)

const (
	formNone = iota
	formTwo
	formFN
)

func formOf(hdr uint32) (form, fn int) {
	r := l1.RICHFromRaw(hdr)
	if r.F != 3 && r.F != 5 {
		return formNone, 0
	}
	switch {
	case r.S == 0 && r.M == 1:
		return formTwo, 0
	case r.S == 2 && r.M == 4:
		return formFN, int(r.CC >> 4)
	}
	return formNone, 0
}

func transpose(tch []uint8) []uint8 {
	t := make([]uint8, TCHBits)
	for i := range t {
		t[i] = tch[16*(i%16)+i/16]
	}
	return t
}

func swap8(x []uint8) []uint8 {
	out := make([]uint8, ambe.Bits2400FEC)
	for j := range out {
		out[j] = x[16*(j/16)+((j%16)^8)]
	}
	return out
}

func whole(tch []uint8, form, fn int) [][]uint8 {
	switch form {
	case formTwo:
		return [][]uint8{swap8(tch[0:80]), swap8(tch[80:160])}
	case formFN:
		t := transpose(tch)
		switch fn {
		case 1:
			return [][]uint8{t[0:80], t[80:160]}
		case 2:
			return [][]uint8{t[32:112], t[112:192]}
		case 3:
			return [][]uint8{t[64:144], t[144:224]}
		}
	}
	return nil
}

func sheetsOK(s [][]uint8) bool {
	if len(s) == 0 {
		return false
	}
	for _, ch := range s {
		if _, d := ambe.Decode2400(ch); d > ambe2c.PairMaxDist {
			return false
		}
	}
	return true
}

func mask(tch []uint8, init int) []uint8 {
	m := l1.ServiceTCHMask(init)
	out := make([]uint8, len(tch))
	for i := range tch {
		out[i] = (tch[i] ^ m[i]) & 1
	}
	return out
}

type held struct {
	raw []uint8
	hdr uint32
	no  int64
}

type sheet struct {
	ch     []uint8
	params []uint8
	dist   int
	good   bool
}

type Unit struct{ sheets []sheet }

type Voice struct {
	wc      int
	hint    int
	votes   map[int]int
	cand    []int
	sinceN  int
	pend    []held
	picked  int
	noteWhy string
	carry   []uint8
	carryFN int
	carryNo int64
	stream  *ambe2c.Stream
}

func New(wc, hint int) *Voice {
	v := &Voice{wc: -1, hint: hint, votes: map[int]int{}, picked: -1, carryFN: -1}
	if wc >= 0 {
		v.wc, v.noteWhy = wc, "（固定）"
	}
	return v
}

func (v *Voice) Name() string { return "AMBE+ 2400/1600（TCH 256 f80）" }

func (v *Voice) Key() (wc int, ok bool) { return v.wc, v.wc >= 0 }

func (v *Voice) Transport(f voice.Frame) (voice.Unit, bool, error) {
	if len(f.Bits) != TCHBits {
		return voice.Unit{}, false, fmt.Errorf("TCH が %d ビットではなく %d", TCHBits, len(f.Bits))
	}
	h := held{raw: mask(f.Bits, f.Init), hdr: f.Hdr, no: f.No}
	if v.wc < 0 {
		v.learn(h)
		v.pend = append(v.pend, h)
		if over := len(v.pend) - maxPending; over > 0 {
			v.pend = v.pend[over:]
		}
		v.decide()
		if v.wc < 0 {
			return voice.Unit{}, false, nil
		}
		pend := v.pend
		v.pend = nil
		var all []sheet
		for _, p := range pend {
			all = append(all, v.split(p)...)
		}
		return v.unit(all)
	}
	return v.unit(v.split(h))
}

func (v *Voice) split(h held) []sheet {
	form, fn := formOf(h.hdr)
	tch := mask(h.raw, v.wc)
	var out [][]uint8
	switch form {
	case formTwo:
		out = [][]uint8{swap8(tch[0:80]), swap8(tch[80:160])}
		v.carryFN = -1
	case formFN:
		t := transpose(tch)
		switch fn {
		case 1:
			out = [][]uint8{t[0:80], t[80:160]}
			v.keep(t[160:208], 1, h.no)
		case 2:
			out = [][]uint8{v.join(1, h.no, t[0:32]), t[32:112], t[112:192]}
			v.keep(t[192:208], 2, h.no)
		case 3:
			out = [][]uint8{v.join(2, h.no, t[0:64]), t[64:144], t[144:224]}
			v.carryFN = -1
		default:
			v.carryFN = -1
		}
	default:
		v.carryFN = -1
	}
	sheets := make([]sheet, len(out))
	for i, ch := range out {
		if ch == nil {
			continue
		}
		params, d := ambe.Decode2400(ch)
		sheets[i] = sheet{ch: ch, params: params, dist: d, good: d <= ambe2c.PairMaxDist}
	}
	return sheets
}

func (v *Voice) keep(rest []uint8, fn int, no int64) {
	v.carry, v.carryFN, v.carryNo = append([]uint8(nil), rest...), fn, no
}

func (v *Voice) join(want int, no int64, head []uint8) []uint8 {
	if v.carryFN != want || v.carryNo != no-1 {
		return nil
	}
	return append(append([]uint8(nil), v.carry...), head...)
}

func (v *Voice) learn(h held) {
	form, fn := formOf(h.hdr)
	if form == formNone || (form == formFN && (fn < 1 || fn > 3)) {
		return
	}
	few := v.cand
	if v.hint >= 0 {
		few = append([]int{v.hint}, few...)
	}
	hits := v.try(h.raw, form, fn, few)
	if len(hits) == 0 {
		if len(v.cand) > 0 {
			v.cand, v.sinceN = nil, 0
		}
		if v.sinceN%scanEvery == 0 {
			hits = v.try(h.raw, form, fn, allKeys())
		}
		v.sinceN++
	}
	if len(hits) > 0 {
		v.cand, v.sinceN = hits, 0
	}
}

func (v *Voice) try(raw []uint8, form, fn int, keys []int) []int {
	var hits []int
	seen := map[int]bool{}
	for _, wc := range keys {
		if seen[wc] {
			continue
		}
		seen[wc] = true
		if sheetsOK(whole(mask(raw, wc), form, fn)) {
			hits = append(hits, wc)
			v.votes[wc]++
		}
	}
	return hits
}

var allKeys = sync.OnceValue(func() []int {
	k := make([]int, l1.A1Patterns)
	for i := range k {
		k[i] = i
	}
	return k
})

func (v *Voice) decide() {
	if v.hint >= 0 && v.votes[v.hint] >= 1 {
		v.wc, v.noteWhy = v.hint, "（台帳か前の通話の組）"
		return
	}
	best, n := -1, 0
	for wc, c := range v.votes {
		if c > n || (c == n && wc < best) {
			best, n = wc, c
		}
	}
	if n >= decideVotes {
		v.wc, v.noteWhy = best, "（ビタビの距離から）"
	}
}

func (v *Voice) unit(sheets []sheet) (voice.Unit, bool, error) {
	if len(sheets) == 0 {
		return voice.Unit{}, false, nil
	}
	chk := voice.Check{Valid: true, OK: true}
	var raw []byte
	for _, s := range sheets {
		if s.ch == nil {
			chk.OK = false
			continue
		}
		chk.OK = chk.OK && s.good
		chk.Corrected += s.dist
		for i := 0; i < len(s.params); i += 8 {
			var b byte
			for j := 0; j < 8; j++ {
				b = b<<1 | s.params[i+j]
			}
			raw = append(raw, b)
		}
	}
	u := voice.Unit{Data: Unit{sheets}, Check: chk, Raw: raw, Note: fmt.Sprintf("%s・wc=%d%s", Variant, v.wc, v.noteWhy)}
	if v.picked != v.wc {
		v.picked = v.wc
		u.Choice = &voice.Choice{Codec: Name, Opts: voice.Options{"wc": strconv.Itoa(v.wc)}}
	}
	return u, true, nil
}

func (v *Voice) Erase() (voice.Unit, bool) {
	v.carryFN = -1
	if v.wc < 0 {
		return voice.Unit{}, false
	}
	return voice.Unit{Data: Unit{make([]sheet, 2)}}, true
}

func (v *Voice) Decode(u voice.Unit) ([]int16, error) {
	d, ok := u.Data.(Unit)
	if !ok {
		return nil, fmt.Errorf("AMBE+ 2400/1600 の単位ではない: %T", u.Data)
	}
	out := make([]int16, 0, ambe.SamplesPerFrame*len(d.sheets))
	for _, s := range d.sheets {
		if !s.good && v.stream == nil {
			out = append(out, make([]int16, ambe.SamplesPerFrame)...)
			continue
		}
		if v.stream == nil {
			st, err := ambe2c.NewStream(ambe.Rate2400FEC)
			if err != nil {
				return nil, err
			}
			v.stream = st
		}
		var pcm []int16
		var err error
		if s.good {
			pcm, err = v.stream.Push(s.ch)
		} else {
			pcm, err = v.stream.Lost()
		}
		if err != nil {
			return nil, err
		}
		out = append(out, pcm...)
	}
	return out, nil
}

func (v *Voice) Close() error {
	if v.stream == nil {
		return nil
	}
	err := v.stream.Close()
	v.stream = nil
	return err
}

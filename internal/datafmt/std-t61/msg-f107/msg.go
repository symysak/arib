package msgf107

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/bitpack"
	"github.com/symysak/arib/internal/data"
	"github.com/symysak/arib/internal/sjis"
	scpcf107 "github.com/symysak/arib/internal/std-t61/scpc-f107"
)

const Name = "msg-f107"

const (
	PartSec = 60
	RepeatSec = 60
	fragBits  = 56
)

func init() {
	data.Register(data.Format{
		Name:  Name,
		Desc:  "本編の TCH 256 を FACCH の符号で解いた 107 ビットの文字・位置（ユニットを組む）",
		Ch:    scpcf107.Channel,
		New:   func(data.Options) (data.Reader, error) { return &reader{seen: map[string]float64{}}, nil },
		Probe: probe,
	})
}

func probe(frames []data.Frame) (ok, n int) {
	for _, f := range frames {
		if len(f.Bits) != scpcf107.InfoBits {
			continue
		}
		n++
		if k := bits(P(f.Bits), 4, 4) & 7; f.Slot == scpcf107.SlotOther || k <= 1 {
			ok++
		}
	}
	return
}

func bits(b []uint8, from, n int) int {
	v := 0
	for _, x := range b[from : from+n] {
		v = v<<1 | int(x&1)
	}
	return v
}

func P(d []uint8) []uint8 {
	p := append([]uint8(nil), d[:104]...)
	for w := 8; w+16 <= 104; w += 16 {
		copy(p[w:w+8], d[w+8:w+16])
		copy(p[w+8:w+16], d[w:w+8])
	}
	return p
}

type reader struct {
	have  bool
	id, n int
	parts map[int][]uint8
	t0    float64
	seen  map[string]float64
}

func (r *reader) Read(f data.Frame) []data.Event {
	if len(f.Bits) != scpcf107.InfoBits {
		return nil
	}
	if r.have && (f.TimeSec-r.t0 > PartSec || f.TimeSec < r.t0) {
		r.have = false
	}
	if f.Slot == scpcf107.SlotOther {
		if r.dup("raw", f.Bits, f.TimeSec) {
			return nil
		}
		return []data.Event{{Kind: data.KindMessage, No: f.No, TimeSec: f.TimeSec, Format: Name,
			Label: "データ 107 ビット（読まない形）", Raw: bitpack.ToBytes(f.Bits)}}
	}
	p := P(f.Bits)
	k, ns, id := bits(p, 4, 4)&7, bits(p, 16, 6), bits(p, 24, 10)
	frag := p[48:104]
	switch {
	case k == 0 && ns > 0:
		r.have, r.id, r.n, r.parts, r.t0 = true, id, ns, map[int][]uint8{0: frag}, f.TimeSec
	case k == 1 && ns >= 2 && r.have && id == r.id && ns <= r.n:
		r.parts[ns-1] = frag
	default:
		return nil
	}
	if len(r.parts) < r.n {
		return nil
	}
	var A []uint8
	for i := range r.n {
		A = append(A, r.parts[i]...)
	}
	r.have = false
	if r.dup(fmt.Sprint(id), A, f.TimeSec) {
		return nil
	}
	return body(f, A, id, r.n)
}

func (r *reader) dup(key string, b []uint8, t float64) bool {
	for k, s := range r.seen {
		if t-s > RepeatSec || t < s {
			delete(r.seen, k)
		}
	}
	k := key + "/" + fmt.Sprintf("%X", bitpack.ToBytes(b))
	if _, ok := r.seen[k]; ok {
		return true
	}
	r.seen[k] = t
	return false
}

func body(f data.Frame, A []uint8, id, n int) []data.Event {
	from := fmt.Sprintf("ID %d", id)
	ev := data.Event{No: f.No, TimeSec: f.TimeSec, Format: Name, From: from, Count: n, Raw: bitpack.ToBytes(A)}
	switch typ := bits(A, 8, 8); typ {
	case 0xA1:
		var raw []byte
		for i := 0; i < 29 && 40+8*i <= len(A); i++ {
			c := byte(bits(A, 32+8*i, 8))
			if c == 0 {
				break
			}
			raw = append(raw, c)
		}
		text := clean(raw)
		ev.Kind, ev.Label = data.KindMessage, text
		ev.Rows = []data.Row{{Name: "種別", Text: "0xA1（文字）"}, {Name: "ユニット", Text: fmt.Sprint(n)}, {Name: "本文", Text: text}}
	case 0xA2:
		if len(A) < 320 {
			ev.Kind, ev.Label = data.KindMessage, fmt.Sprintf("種別 0xA2（位置）だが本体が %d ビットしかない", len(A))
			break
		}
		lat, lon := float64(bits(A, 43, 21))/36000, float64(bits(A, 73, 23))/36000
		var raw []byte
		for i := range 20 {
			raw = append(raw, byte(bits(A, 160+8*i, 8)))
		}
		for len(raw) > 0 && raw[len(raw)-1] == 0 {
			raw = raw[:len(raw)-1]
		}
		name := clean(raw)
		ev.Kind, ev.Label = data.KindPosition, strings.TrimSpace("位置 "+name)
		ev.Pos = &data.Position{Lat: lat, Lon: lon, Heading: -1}
		ev.Rows = []data.Row{{Name: "種別", Text: "0xA2（位置）"}, {Name: "緯度", Text: fmt.Sprintf("%.6f°", lat)}, {Name: "経度", Text: fmt.Sprintf("%.6f°", lon)},
			{Name: "名前", Text: name}, {Name: "測地系", Text: "分からない（世界測地系として出す）"}}
	default:
		ev.Kind, ev.Label = data.KindMessage, fmt.Sprintf("種別 0x%02X（読まない形）", typ)
	}
	return []data.Event{ev}
}

func clean(raw []byte) string {
	s, _ := sjis.Decode(raw)
	s = strings.Map(func(c rune) rune {
		if c < 0x20 {
			return ' '
		}
		return c
	}, s)
	return strings.TrimRight(s, " ")
}

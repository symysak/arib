package scpca1u116

import (
	"github.com/symysak/arib/internal/data"
	"github.com/symysak/arib/internal/std-t61/fec"
	"github.com/symysak/arib/internal/std-t61/l1"
	scpca1f40 "github.com/symysak/arib/internal/std-t61/scpc-a1f40"
)

const (
	Bits = l1.A1TCH1Bits
	DataBits = 116
	InfoBits = DataBits + 12
	SyncDataBits = 100
	SyncInfoBits = SyncDataBits + 12
	SyncBits = 44
	Patterns = 512

	Channel     data.Channel = "T61-A1-U116"
	SyncChannel data.Channel = "T61-A1-S100"
	Name     = "u116"
	SyncName = "s100"

	MaxErrs = 4
	syncMatch = 39
)

const (
	PolyA uint16 = 0x80F
	PolyB uint16 = 0x539
)

const SyncPattern uint64 = 0x81D75989089

func CRC12(bits []uint8, poly uint16) uint16 {
	var reg uint16
	for _, d := range bits {
		fb := (reg>>11 ^ uint16(d)) & 1
		reg = (reg << 1) & 0xFFF
		if fb == 1 {
			reg ^= poly
		}
	}
	return reg
}

func Poly(info []uint8) uint16 {
	n := len(info) - 12
	if n <= 0 {
		return 0
	}
	got := uint16(fec.BitsToUint(info[n:]))
	for _, p := range []uint16{PolyA, PolyB} {
		if CRC12(info[:n], p) == got {
			return p
		}
	}
	return 0
}

func blockTable(n, cols int) []int {
	r, l := n/cols, n%cols
	t := make([]int, n)
	for i := range t {
		c := i % cols
		t[i] = c*r + min(c, l) + i/cols
	}
	return t
}

type section struct {
	base int
	tab  []int
	keep int
}

var (
	uSecs = []section{{0, blockTable(92, 10), 40}, {92, blockTable(92, 10), 40}, {184, blockTable(108, 8), 48}}
	sSecs = []section{{44, blockTable(124, 9), 56}, {168, blockTable(124, 9), 56}}
)

func IsSync(tch1 []uint8) bool {
	if len(tch1) < SyncBits {
		return false
	}
	m := 0
	for i := range SyncBits {
		if tch1[i]&1 == uint8(SyncPattern>>(SyncBits-1-i)&1) {
			m++
		}
	}
	return m >= syncMatch
}

type Result struct {
	Sync bool
	WC int
	Info []uint8
	Errs []int
	Poly uint16
}

func (r Result) OK() bool {
	if r.Poly == 0 || len(r.Errs) == 0 {
		return false
	}
	for _, e := range r.Errs {
		if e > MaxErrs {
			return false
		}
	}
	return true
}

func (r Result) Name() string {
	if r.Sync {
		return SyncName
	}
	return Name
}

func Decode(soft []float32, wc int, sync bool) Result {
	r := Result{Sync: sync, WC: wc}
	if len(soft) != Bits {
		return r
	}
	secs, off := uSecs, 0
	if sync {
		secs, off = sSecs, SyncBits
	}
	pn := fec.PN95(wc, Bits-off)
	for _, sc := range secs {
		code := make([]float32, len(sc.tab))
		for i, p := range sc.tab {
			v := soft[sc.base+p]
			if pn[sc.base-off+p] == 1 {
				v = -v
			}
			code[i] = v
		}
		info, e := scpca1f40.Viterbi(code, true)
		r.Info = append(r.Info, info[:sc.keep]...)
		r.Errs = append(r.Errs, e)
	}
	r.Poly = Poly(r.Info)
	return r
}

func sectionErrs(soft []float32, wc int, sync bool) int {
	sc, off := uSecs[0], 0
	if sync {
		sc, off = sSecs[0], SyncBits
	}
	pn := fec.PN95(wc, sc.base-off+len(sc.tab))
	code := make([]float32, len(sc.tab))
	for i, p := range sc.tab {
		v := soft[sc.base+p]
		if pn[sc.base-off+p] == 1 {
			v = -v
		}
		code[i] = v
	}
	_, e := scpca1f40.Viterbi(code, true)
	return e
}

func Search(soft []float32, sync bool) (Result, bool) {
	if len(soft) != Bits {
		return Result{}, false
	}
	var hit Result
	hits := 0
	for wc := range Patterns {
		if sectionErrs(soft, wc, sync) > MaxErrs {
			continue
		}
		if r := Decode(soft, wc, sync); r.OK() {
			hit, hits = r, hits+1
		}
	}
	return hit, hits == 1
}

func Encode(d []uint8, poly uint16, wc int) []uint8 {
	return encode(d, DataBits, poly, wc, uSecs, 0)
}

func EncodeSync(d []uint8, poly uint16, wc int) []uint8 {
	out := encode(d, SyncDataBits, poly, wc, sSecs, SyncBits)
	for i := range SyncBits {
		out[i] = uint8(SyncPattern >> (SyncBits - 1 - i) & 1)
	}
	return out
}

func encode(d []uint8, n int, poly uint16, wc int, secs []section, off int) []uint8 {
	info := make([]uint8, n+12)
	copy(info, d)
	copy(info[n:], fec.UintToBits(uint64(CRC12(info[:n], poly)), 12))
	out := make([]uint8, Bits)
	at := 0
	for _, sc := range secs {
		in := append(append([]uint8(nil), info[at:at+sc.keep]...), make([]uint8, 6)...)
		at += sc.keep
		code := fec.ConvEncodeG(in, 7, 0o155, 0o117)
		for i, p := range sc.tab {
			out[sc.base+p] = code[i]
		}
	}
	pn := fec.PN95(wc, Bits-off)
	for k := range pn {
		out[off+k] ^= pn[k]
	}
	return out
}

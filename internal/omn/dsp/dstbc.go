package dsp

import (
	"math"
	"math/cmplx"

	"github.com/symysak/arib/internal/omn"
)

const (
	SymbolRate = 16000.0
	SlotSymbols = omn.SlotBits / 2
	Blocks = SlotSymbols / 2
	AnchorBlock = 29
	FixedFirst = AnchorBlock
	FixedLast  = 41
	FixedSymbols = 2 * (FixedLast - FixedFirst + 1)
	FixedStart = 2 * FixedFirst
	NumStates = 24
)

type state struct{ a, b complex128 }

func (s state) mul(x0, x1 complex128) state {
	return state{s.a*x0 - cmplx.Conj(s.b)*x1, s.b*x0 + cmplx.Conj(s.a)*x1}
}

func (s state) symbols() (complex128, complex128) { return s.a, -cmplx.Conj(s.b) }

func XOf(b0, b1, b2, b3 uint8) (complex128, complex128) {
	sg := func(b uint8) float64 { return 1 - 2*float64(b&1) }
	x0 := complex(sg(b1), sg(b0)) / 2
	x1 := complex(sg(b3), sg(b2)) / 2 * cmplx.Rect(1, -math.Pi/4)
	return x0, x1
}

var group, next, xbits, gens, prevs = buildGroup()

func key(s state) [4]int64 {
	r := func(v float64) int64 { return int64(math.Round(v * 1e6)) }
	return [4]int64{r(real(s.a)), r(imag(s.a)), r(real(s.b)), r(imag(s.b))}
}

func buildGroup() (group [NumStates]state, next [NumStates][16]uint8, xbits [16][4]uint8, gens [16][2]complex128,
	prevs [NumStates][16][2]uint8) {
	for k := 0; k < 16; k++ {
		xbits[k] = [4]uint8{uint8(k >> 3 & 1), uint8(k >> 2 & 1), uint8(k >> 1 & 1), uint8(k & 1)}
		x0, x1 := XOf(xbits[k][0], xbits[k][1], xbits[k][2], xbits[k][3])
		gens[k] = [2]complex128{x0, x1}
	}
	idx := map[[4]int64]int{}
	list := []state{{1, 0}}
	idx[key(list[0])] = 0
	for i := 0; i < len(list); i++ {
		for k := 0; k < 16; k++ {
			n := list[i].mul(gens[k][0], gens[k][1])
			if _, ok := idx[key(n)]; !ok {
				idx[key(n)] = len(list)
				list = append(list, n)
			}
		}
	}
	if len(list) != NumStates {
		panic("dstbc: 群の位数が 24 でない")
	}
	copy(group[:], list)
	var cnt [NumStates]int
	for s := 0; s < NumStates; s++ {
		for k := 0; k < 16; k++ {
			n := idx[key(group[s].mul(gens[k][0], gens[k][1]))]
			next[s][k] = uint8(n)
			prevs[n][cnt[n]] = [2]uint8{uint8(s), uint8(k)}
			cnt[n]++
		}
	}
	for _, c := range cnt {
		if c != 16 {
			panic("dstbc: 枝の数が 16 でない")
		}
	}
	return
}

func xIndex(b []uint8) int { return int(b[0]&1)<<3 | int(b[1]&1)<<2 | int(b[2]&1)<<1 | int(b[3]&1) }

func Modulate(bits []uint8) []complex128 {
	var st [Blocks]uint8
	st[AnchorBlock] = 0
	for b := AnchorBlock + 1; b < Blocks; b++ {
		st[b] = next[st[b-1]][xIndex(bits[4*b:])]
	}
	for b := AnchorBlock; b >= 1; b-- {
		x := xIndex(bits[4*b:])
		for _, p := range prevs[st[b]] {
			if int(p[1]) == x {
				st[b-1] = p[0]
				break
			}
		}
	}
	out := make([]complex128, SlotSymbols)
	for b := 0; b < Blocks; b++ {
		out[2*b], out[2*b+1] = group[st[b]].symbols()
	}
	return out
}

type Template struct {
	Sym    [FixedSymbols]complex128
	States [FixedLast - FixedFirst + 1]uint8
	Kind   omn.Kind
	Slot   int
	Super  bool
	Call   bool
}

func MakeTemplate(kind omn.Kind, slot int, super, call bool) Template {
	b := make([]uint8, omn.SlotBits)
	omn.Fixed(b, kind, slot, super, call)
	omn.ScrambleBits(b)
	t := Template{Kind: kind, Slot: slot, Super: super, Call: call}
	s := uint8(0)
	for i := 0; i <= FixedLast-FixedFirst; i++ {
		blk := FixedFirst + i
		if i > 0 {
			s = next[s][xIndex(b[4*blk:])]
		}
		t.States[i] = s
		t.Sym[2*i], t.Sym[2*i+1] = group[s].symbols()
	}
	return t
}

var Templates = func() (t [64]Template) {
	for slot := 0; slot < 4; slot++ {
		for _, kind := range []omn.Kind{omn.KindFACCH, omn.KindTCH} {
			for _, super := range []bool{false, true} {
				for _, call := range []bool{false, true} {
					t[templateIndex(kind, slot, super, call)] = MakeTemplate(kind, slot, super, call)
				}
			}
		}
	}
	return
}()

func templateIndex(kind omn.Kind, slot int, super, call bool) int {
	i := slot * 8
	if kind == omn.KindTCH {
		i += 4
	}
	if super {
		i += 2
	}
	if call {
		i++
	}
	return i
}

type Channel struct{ G1, G2 complex128 }

func (c Channel) predict(s state) (complex128, complex128) {
	return c.G1*s.a + c.G2*s.b, c.G2*cmplx.Conj(s.a) - c.G1*cmplx.Conj(s.b)
}

func fitChannel(r []complex128, st []uint8, blocks []int) (Channel, float64) {
	var a11, a12, a22 complex128
	var y1, y2 complex128
	var py float64
	for _, b := range blocks {
		s := group[st[b]]
		rows := [2][2]complex128{{s.a, s.b}, {-cmplx.Conj(s.b), cmplx.Conj(s.a)}}
		ys := [2]complex128{r[2*b], r[2*b+1]}
		for k := 0; k < 2; k++ {
			p, q := rows[k][0], rows[k][1]
			a11 += cmplx.Conj(p) * p
			a12 += cmplx.Conj(p) * q
			a22 += cmplx.Conj(q) * q
			y1 += cmplx.Conj(p) * ys[k]
			y2 += cmplx.Conj(q) * ys[k]
			py += real(ys[k])*real(ys[k]) + imag(ys[k])*imag(ys[k])
		}
	}
	det := a11*a22 - a12*cmplx.Conj(a12)
	if cmplx.Abs(det) < 1e-12 {
		return Channel{}, 1
	}
	g1 := (a22*y1 - a12*y2) / det
	g2 := (a11*y2 - cmplx.Conj(a12)*y1) / det
	c := Channel{g1, g2}
	var res float64
	for _, b := range blocks {
		p0, p1 := c.predict(group[st[b]])
		res += sq(r[2*b]-p0) + sq(r[2*b+1]-p1)
	}
	if py == 0 {
		return c, 1
	}
	return c, res / py
}

func sq(v complex128) float64 { return real(v)*real(v) + imag(v)*imag(v) }

func viterbi(r []complex128, c Channel, st []uint8) {
	var pred [NumStates][2]complex128
	for s := 0; s < NumStates; s++ {
		pred[s][0], pred[s][1] = c.predict(group[s])
	}
	bm := func(b, s int) float64 { return sq(r[2*b]-pred[s][0]) + sq(r[2*b+1]-pred[s][1]) }
	var met, nmet [NumStates]float64
	var back [Blocks][NumStates]uint8
	for s := 0; s < NumStates; s++ {
		met[s] = bm(0, s)
	}
	inf := math.Inf(1)
	for b := 1; b < Blocks; b++ {
		for s := 0; s < NumStates; s++ {
			best, bi := inf, 0
			for i, p := range prevs[s] {
				if m := met[p[0]]; m < best {
					best, bi = m, i
				}
			}
			back[b][s] = uint8(bi)
			nmet[s] = best + bm(b, s)
		}
		met = nmet
		if b == AnchorBlock {
			for s := 1; s < NumStates; s++ {
				met[s] = inf
			}
		}
	}
	s := 0
	for k := 1; k < NumStates; k++ {
		if met[k] < met[s] {
			s = k
		}
	}
	st[Blocks-1] = uint8(s)
	for b := Blocks - 1; b >= 1; b-- {
		st[b-1] = prevs[st[b]][back[b][st[b]]][0]
	}
}

func softBits(r []complex128, c Channel, fixedSt *[FixedLast - FixedFirst + 1]uint8, noise float64, out []float32) {
	if noise <= 0 {
		noise = 1e-9
	}
	var pred [NumStates][2]complex128
	for s := 0; s < NumStates; s++ {
		pred[s][0], pred[s][1] = c.predict(group[s])
	}
	bm := func(b, s int) float64 { return -(sq(r[2*b]-pred[s][0]) + sq(r[2*b+1]-pred[s][1])) / noise }
	inf := math.Inf(-1)
	allow := func(b, s int) bool {
		if b == AnchorBlock {
			return s == 0
		}
		if b > FixedFirst && b <= FixedLast {
			return int(fixedSt[b-FixedFirst]) == s
		}
		return true
	}
	var al [Blocks][NumStates]float64
	for s := 0; s < NumStates; s++ {
		al[0][s] = bm(0, s)
	}
	for b := 1; b < Blocks; b++ {
		for s := 0; s < NumStates; s++ {
			if !allow(b, s) {
				al[b][s] = inf
				continue
			}
			best := inf
			for _, p := range prevs[s] {
				best = math.Max(best, al[b-1][p[0]])
			}
			al[b][s] = best + bm(b, s)
		}
	}
	var be [Blocks][NumStates]float64
	for b := Blocks - 2; b >= 0; b-- {
		for s := 0; s < NumStates; s++ {
			best := inf
			for x := 0; x < 16; x++ {
				n := int(next[s][x])
				if !allow(b+1, n) {
					continue
				}
				best = math.Max(best, be[b+1][n]+bm(b+1, n))
			}
			be[b][s] = best
		}
	}
	for i := 0; i < 4; i++ {
		out[i] = 0
	}
	for b := 1; b < Blocks; b++ {
		for i := 0; i < 4; i++ {
			m0, m1 := inf, inf
			for s := 0; s < NumStates; s++ {
				if math.IsInf(al[b-1][s], -1) {
					continue
				}
				for x := 0; x < 16; x++ {
					n := int(next[s][x])
					if !allow(b, n) {
						continue
					}
					v := al[b-1][s] + bm(b, n) + be[b][n]
					if xbits[x][i] == 0 {
						m0 = math.Max(m0, v)
					} else {
						m1 = math.Max(m1, v)
					}
				}
			}
			v := m0 - m1
			if math.IsNaN(v) {
				v = 0
			}
			v = math.Max(-30, math.Min(30, v))
			out[4*b+i] = float32(v)
		}
	}
}

func Detect(r []complex128, t *Template) ([]float32, Channel, float64) {
	st := make([]uint8, Blocks)
	fixed := make([]int, 0, FixedLast-FixedFirst+1)
	for i := range t.States {
		st[FixedFirst+i] = t.States[i]
		fixed = append(fixed, FixedFirst+i)
	}
	c, _ := fitChannel(r, st, fixed)
	viterbi(r, c, st)
	all := make([]int, 0, Blocks-1)
	for b := 1; b < Blocks; b++ {
		all = append(all, b)
	}
	c, res := fitChannel(r, st, all)
	viterbi(r, c, st)
	c, res = fitChannel(r, st, all)
	var pw float64
	for _, v := range r[2:] {
		pw += sq(v)
	}
	noise := res * pw / float64(len(r)-2)
	soft := make([]float32, omn.SlotBits)
	softBits(r, c, &t.States, noise, soft)
	return soft, c, res
}

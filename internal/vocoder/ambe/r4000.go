package ambe

import "math"


const Bits4000FEC = 128

const Params4000 = 80

const protBits = 36

const tailBits = 6

const codedBits = (protBits + tailBits) * 2

const g0, g1 = 0x4f, 0x6d

var chanPos = func() (p [Bits4000FEC]int) {
	for i := range p {
		col, row := i/12, i%12
		if row < 8 {
			p[i] = row*11 + col
		} else {
			p[i] = 88 + (row-8)*10 + col
		}
	}
	return p
}()

var trans = func() (t [64][2]struct{ out, next uint8 }) {
	for s := 0; s < 64; s++ {
		for b := 0; b < 2; b++ {
			reg := (s<<1 | b) & 0x7f
			t[s][b].out = uint8(parity(reg&g0)<<1 | parity(reg&g1))
			t[s][b].next = uint8(reg & 0x3f)
		}
	}
	return t
}()

func parity(x int) int {
	x ^= x >> 4
	x ^= x >> 2
	x ^= x >> 1
	return x & 1
}

func Encode4000(params []uint8) []uint8 {
	coded := make([]uint8, 0, Bits4000FEC)
	s := uint8(0)
	for i := 0; i < protBits+tailBits; i++ {
		b := uint8(0)
		if i < protBits {
			b = params[i] & 1
		}
		tr := trans[s][b]
		coded = append(coded, tr.out>>1, tr.out&1)
		s = tr.next
	}
	for _, b := range params[protBits:Params4000] {
		coded = append(coded, b&1)
	}
	ch := make([]uint8, Bits4000FEC)
	for i, b := range coded {
		ch[chanPos[i]] = b
	}
	return ch
}

func Decode4000(ch []uint8) (params []uint8, dist int) {
	var coded [Bits4000FEC]uint8
	for i := range coded {
		coded[i] = ch[chanPos[i]] & 1
	}
	const inf = 1 << 30
	var metric [64]int
	for i := 1; i < 64; i++ {
		metric[i] = inf
	}
	steps := protBits + tailBits
	var from [protBits + tailBits][64]uint8
	for k := 0; k < steps; k++ {
		rx := coded[2*k]<<1 | coded[2*k+1]
		var next [64]int
		for i := range next {
			next[i] = inf
		}
		maxIn := 1
		if k >= protBits {
			maxIn = 0
		}
		for s := 0; s < 64; s++ {
			if metric[s] >= inf {
				continue
			}
			for b := 0; b <= maxIn; b++ {
				tr := trans[s][b]
				d := metric[s] + int((tr.out^rx)>>1) + int((tr.out^rx)&1)
				if d < next[tr.next] {
					next[tr.next] = d
					from[k][tr.next] = uint8(s)
				}
			}
		}
		metric = next
	}
	params = make([]uint8, Params4000)
	s := uint8(0)
	for k := steps - 1; k >= 0; k-- {
		ps := from[k][s]
		if k < protBits {
			params[k] = s & 1
		}
		s = ps
	}
	copy(params[protBits:], coded[codedBits:])
	return params, metric[0]
}

func Decode4000Soft(soft []float32) (params []uint8, dist int) {
	var coded [Bits4000FEC]float32
	for i := range coded {
		coded[i] = soft[chanPos[i]]
	}
	inf := float32(math.Inf(1))
	var metric [64]float32
	for i := 1; i < 64; i++ {
		metric[i] = inf
	}
	steps := protBits + tailBits
	var from [protBits + tailBits][64]uint8
	cost := func(r float32, y uint8) float32 {
		if (y == 0) == (r >= 0) {
			return 0
		}
		if r < 0 {
			return -r
		}
		return r
	}
	for k := 0; k < steps; k++ {
		r0, r1 := coded[2*k], coded[2*k+1]
		var next [64]float32
		for i := range next {
			next[i] = inf
		}
		maxIn := 1
		if k >= protBits {
			maxIn = 0
		}
		for s := 0; s < 64; s++ {
			if metric[s] == inf {
				continue
			}
			for b := 0; b <= maxIn; b++ {
				tr := trans[s][b]
				d := metric[s] + cost(r0, tr.out>>1) + cost(r1, tr.out&1)
				if d < next[tr.next] {
					next[tr.next] = d
					from[k][tr.next] = uint8(s)
				}
			}
		}
		metric = next
	}
	params = make([]uint8, Params4000)
	s := uint8(0)
	for k := steps - 1; k >= 0; k-- {
		ps := from[k][s]
		if k < protBits {
			params[k] = s & 1
		}
		s = ps
	}
	for i := codedBits; i < Bits4000FEC; i++ {
		if coded[i] < 0 {
			params[protBits+i-codedBits] = 1
		}
	}
	re := Encode4000(params)
	for i := 0; i < codedBits; i++ {
		p := chanPos[i]
		if re[p] != hardOf(soft[p]) {
			dist++
		}
	}
	return params, dist
}

func hardOf(r float32) uint8 {
	if r < 0 {
		return 1
	}
	return 0
}

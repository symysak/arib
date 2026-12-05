package omn

import (
	"math"

	"github.com/symysak/arib/internal/rcr39qpsk/l1"
)


const (
	nState = 32
	listSize = 8
)

var convOut = func() (t [nState][2][2]uint8) {
	for st := 0; st < nState; st++ {
		for b := 0; b < 2; b++ {
			in := []uint8{uint8(st >> 4 & 1), uint8(st >> 3 & 1), uint8(st >> 2 & 1), uint8(st >> 1 & 1), uint8(st & 1), uint8(b)}
			y := l1.Encode(in)
			t[st][b] = [2]uint8{y[10], y[11]}
		}
	}
	return
}()

var facchKnown = func() (k [facchInfo]int8) {
	for i := range k {
		k[i] = -1
	}
	for i := 0; i < 8; i++ {
		k[i] = 1
	}
	for i := facchMsg - 3; i < facchMsg; i++ {
		k[i] = 0
	}
	for i := facchMsg + 16; i < facchInfo; i++ {
		k[i] = 0
	}
	return
}()

func listViterbi(soft []float32, known []int8) [][]uint8 {
	n := len(soft) / 2
	inf := float32(math.Inf(1))
	hist := make([][nState][listSize]uint8, n)
	var cur [nState][listSize]float32
	for s := range cur {
		for r := range cur[s] {
			cur[s][r] = inf
		}
	}
	cur[0][0] = 0
	for i := 0; i < n; i++ {
		r1, r2 := soft[2*i], soft[2*i+1]
		var next [nState][listSize]float32
		for ns := 0; ns < nState; ns++ {
			b := ns & 1
			var src [2]int
			var bm [2]float32
			ok := known[i] < 0 || int(known[i]) == b
			for x := 0; x < 2; x++ {
				src[x] = ns>>1 | x<<4
				y := convOut[src[x]][b]
				bm[x] = cost(r1, y[0]) + cost(r2, y[1])
			}
			var at [2]int
			for r := 0; r < listSize; r++ {
				next[ns][r] = inf
				if !ok {
					continue
				}
				m0, m1 := inf, inf
				if at[0] < listSize && cur[src[0]][at[0]] != inf {
					m0 = cur[src[0]][at[0]] + bm[0]
				}
				if at[1] < listSize && cur[src[1]][at[1]] != inf {
					m1 = cur[src[1]][at[1]] + bm[1]
				}
				x := 0
				if m1 < m0 {
					x = 1
				}
				m := min(m0, m1)
				if m == inf {
					continue
				}
				hist[i][ns][r] = uint8(src[x]<<3 | at[x])
				next[ns][r] = m
				at[x]++
			}
		}
		cur = next
	}
	var out [][]uint8
	for r := 0; r < listSize && cur[0][r] != inf; r++ {
		bits := make([]uint8, n)
		st, rk := 0, r
		for i := n - 1; i >= 0; i-- {
			bits[i] = uint8(st & 1)
			c := hist[i][st][rk]
			st, rk = int(c>>3), int(c&7)
		}
		out = append(out, bits)
	}
	return out
}

func cost(r float32, y uint8) float32 {
	if (y == 0) == (r >= 0) {
		return 0
	}
	if r < 0 {
		return -r
	}
	return r
}

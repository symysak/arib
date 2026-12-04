package decoder

import (
	"math"
	"sort"

	"github.com/symysak/arib/internal/std-t61/l1"
)

var coarseWords = func() []uint32 {
	out := make([]uint32, 0, len(l1.SyncWords))
	for _, sw := range l1.SyncWords {
		var v uint32
		for _, b := range sw.Bits[:20] {
			v = v<<1 | uint32(b&1)
		}
		out = append(out, v)
	}
	return out
}()

var coarseSigns = func() [][20]float32 {
	out := make([][20]float32, len(coarseWords))
	for k, w := range coarseWords {
		for i := 0; i < 20; i++ {
			out[k][i] = 1 - 2*float32(w>>(19-i)&1)
		}
	}
	return out
}()

const (
	coarseMinSW = 3
	coarseMinZ = 6.0
	coarseSoftMinRICH = 2
	coarseExactBonus = 1 << 12
	coarseMaxTries = 4
)

func coarseCheck(soft []float32) int {
	n := len(soft)
	if n < 2*l1.FrameBits/4 {
		return 0
	}
	var g [l1.FrameBits]float32
	var c [l1.FrameBits]int
	for i := 0; i+1 < n; i += 2 {
		x, y := soft[i], soft[i+1]
		a := float32(math.Sqrt(float64(x*x + y*y)))
		if a == 0 {
			continue
		}
		g[i%l1.FrameBits] += x / a
		g[(i+1)%l1.FrameBits] += y / a
		c[i%l1.FrameBits]++
		c[(i+1)%l1.FrameBits]++
	}
	const sigma = math.Sqrt2 / 2
	type cand struct {
		z float64
		p int
	}
	var cs []cand
	for p := 0; p < l1.FrameBits; p += 2 {
		m := 0
		for i := 0; i < 20; i++ {
			m += c[(p+i)%l1.FrameBits]
		}
		if m == 0 {
			continue
		}
		norm := 1 / (sigma * math.Sqrt(float64(m)))
		best := 0.0
		for k := range coarseSigns {
			var acc float32
			sg := &coarseSigns[k]
			for i := 0; i < 20; i++ {
				acc += g[(p+i)%l1.FrameBits] * sg[i]
			}
			best = max(best, float64(acc)*norm)
		}
		if best >= coarseMinZ {
			cs = append(cs, cand{best, p})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].z > cs[j].z })
	soft2 := 0
	for i, cd := range cs {
		if i == coarseMaxTries {
			break
		}
		if r, n := coarseRICH(soft, cd.p); r >= coarseSoftMinRICH && 3*r >= 2*n {
			soft2 = int(cd.z*16) + r
			break
		}
	}
	return max(soft2, coarseExact(soft))
}

func coarseRICH(soft []float32, sw int) (ok, n int) {
	for p := sw; p+20 <= len(soft); p += l1.FrameBits {
		start := p - l1.SWStart
		e := p + 20 + l1.A1RICHBits
		if start+l1.RIStart < 0 || e > len(soft) {
			continue
		}
		n++
		if l1.DecodeRICH(soft[start+l1.RIStart:start+l1.RIEnd]).OK || l1.DecodeA1RICH(soft[p+20:e]).OK {
			ok++
		}
	}
	return
}

func coarseExact(soft []float32) int {
	var cnt [l1.FrameBits]int
	var w uint32
	bestP, bestN := 0, 0
	for i, v := range soft {
		b := uint32(0)
		if v < 0 {
			b = 1
		}
		w = (w<<1 | b) & 0xFFFFF
		if i < 19 {
			continue
		}
		for _, sw := range coarseWords {
			if w == sw {
				p := (i - 19) % l1.FrameBits
				cnt[p]++
				if cnt[p] > bestN {
					bestP, bestN = p, cnt[p]
				}
				break
			}
		}
	}
	if bestN < coarseMinSW {
		return 0
	}
	r, _ := coarseRICH(soft, bestP)
	return coarseExactBonus + bestN*16 + r
}

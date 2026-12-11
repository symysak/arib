package modem

import (
	"math"
	"math/bits"

	"github.com/symysak/arib/internal/std-28/l1"
)

type Burst struct {
	Phys l1.Phys
	Dir  l1.Dir
	T float64
	Coh, Diff []uint8
	Rel       []float32
	Score float64
	CFO float64
	SNR float64
	Level float64
	Syms []complex64
	theta, alt, margin []float64
	kData              int
	s0, s1 float64
	cand *ref
}

type Hint struct {
	CFOValid bool
	CFO      float64
}

type Demod struct {
	res  *resampler
	mf   *fir
	z    []complex64
	base int
	scan int
	pend []*Burst
	reg  [nHyp][SPS]uint64
	q    [][nHyp]uint8
	t0   float64
	Threshold float64
	CFOHint func(b *Burst) Hint
	refs    []ref
}

type ref struct {
	phys  l1.Phys
	dir   l1.Dir
	k0    int
	kEnd  int
	theta []float64
	want  uint64
	n     int
	maxE  int
	dphi  []float64
	rotD, rotT []complex128
}

const (
	rrcSpan = 4
	keep    = (l1.BurstSymbols + 60) * SPS
)

func New(fsIn, offHz float64) *Demod { return newDemod(fsIn, offHz, false) }

func NewChannelized(fsIn float64) *Demod { return newDemod(fsIn, 0, true) }

func newDemod(fsIn, offHz float64, prefiltered bool) *Demod {
	d := &Demod{res: newResampler(fsIn, offHz, prefiltered), mf: newFIR(rrc(Alpha, SPS, rrcSpan)), Threshold: 0.42}
	d.t0 = float64(d.res.half)/fsIn - float64(rrcSpan*SPS)/RateOut
	for _, p := range []l1.Phys{l1.PhysControl, l1.PhysTraffic} {
		for _, dir := range []l1.Dir{l1.Down, l1.Up} {
			d.refs = append(d.refs, newRef(p, dir))
		}
	}
	d.scan = 0
	return d
}

func dibitPhase(x, y uint8) float64 {
	switch x<<1 | y {
	case 0b11:
		return -3 * math.Pi / 4
	case 0b01:
		return 3 * math.Pi / 4
	case 0b00:
		return math.Pi / 4
	}
	return -math.Pi / 4
}

func knownBits(p l1.Phys, dir l1.Dir) []uint8 {
	pos := l1.UWPos(p)
	b := make([]uint8, pos)
	copy(b[4:], l1.Preamble(pos-4))
	return append(b, l1.UW(p, dir)...)
}

func newRef(p l1.Phys, dir l1.Dir) ref {
	kb := knownBits(p, dir)
	r := ref{phys: p, dir: dir, k0: 2, kEnd: len(kb)/2 - 1}
	r.dphi = make([]float64, r.kEnd+1)
	r.theta = make([]float64, r.kEnd+1)
	for k := r.k0; k <= r.kEnd; k++ {
		r.dphi[k] = dibitPhase(kb[2*k], kb[2*k+1])
		r.theta[k] = r.theta[k-1] + r.dphi[k]
	}
	r.rotD = make([]complex128, r.kEnd+1)
	r.rotT = make([]complex128, r.kEnd+1)
	for k := range r.rotD {
		r.rotD[k] = complex(math.Cos(r.dphi[k]), -math.Sin(r.dphi[k]))
		r.rotT[k] = complex(math.Cos(r.theta[k]), -math.Sin(r.theta[k]))
	}
	r.n = 32
	r.maxE = 12
	if p == l1.PhysTraffic {
		r.n = r.kEnd - r.k0 + 1
		r.maxE = 4
	}
	for k := r.kEnd - r.n + 1; k <= r.kEnd; k++ {
		r.want = r.want<<2 | uint64(kb[2*k])<<1 | uint64(kb[2*k+1])
	}
	return r
}

func dibit(v complex64) uint8 {
	var x, y uint8
	if imag(v) < 0 {
		x = 1
	}
	if real(v) < 0 {
		y = 1
	}
	return x<<1 | y
}

const nHyp = 5

var hypRot = func() (r [nHyp]complex64) {
	for i := range r {
		f := float64(i-nHyp/2) * 25e3
		a := -2 * math.Pi * f / 192000
		r[i] = complex64(complex(math.Cos(a), math.Sin(a)))
	}
	return
}()

func (d *Demod) Feed(x []complex64) []*Burst {
	y := d.mf.run(d.res.run(x))
	d.z = append(d.z, y...)
	for i := len(d.z) - len(y); i < len(d.z); i++ {
		var q [nHyp]uint8
		if i >= SPS {
			v := d.z[i] * complex(real(d.z[i-SPS]), -imag(d.z[i-SPS]))
			for h := range q {
				q[h] = dibit(v * hypRot[h])
			}
		}
		d.q = append(d.q, q)
	}
	var out []*Burst
	for {
		n := d.scan
		i := n - d.base
		if i+(l1.BurstSymbols-14)*SPS+8 >= len(d.z) {
			break
		}
		if i < 0 {
			d.scan = d.base
			continue
		}
		p := n % SPS
		for h := 0; h < nHyp; h++ {
			d.reg[h][p] = d.reg[h][p]<<2 | uint64(d.q[i][h])
		}
		d.scan++
		if b := d.detect(n); b != nil {
			d.offer(b)
		}
		out = d.finalize(n, out)
	}
	if drop := (d.scan - d.base) - keep; drop > 0 {
		d.z = append(d.z[:0], d.z[drop:]...)
		d.q = append(d.q[:0], d.q[drop:]...)
		d.base += drop
	}
	return out
}

func (d *Demod) detect(n int) *Burst {
	var best *Burst
	for ri := range d.refs {
		r := &d.refs[ri]
		mask := uint64(1)<<(2*r.n) - 1
		if r.n >= 32 {
			mask = ^uint64(0)
		}
		pass := false
		for h := 0; h < nHyp && !pass; h++ {
			pass = bits.OnesCount64((d.reg[h][n%SPS]^r.want)&mask) <= r.maxE
		}
		if !pass {
			continue
		}
		s0 := float64(n-d.base) - float64(r.kEnd*SPS)
		bestS, bestM := 0.0, -1.0
		for off := -2.0; off <= 2.0; off++ {
			if m := d.refCorr(r, s0+off); m > bestM {
				bestM, bestS = m, s0+off
			}
		}
		if bestM < d.Threshold-0.2 {
			continue
		}
		c := bestS
		for off := -1.0; off <= 1.0; off += 0.125 {
			if m := d.refCorr(r, c+off); m > bestM {
				bestM, bestS = m, c+off
			}
		}
		if bestM < d.Threshold {
			continue
		}
		if best != nil && best.Score >= bestM {
			continue
		}
		abs := float64(d.base) + bestS
		best = &Burst{Phys: r.phys, Dir: r.dir, Score: bestM, s0: abs, s1: abs + float64((l1.BurstSymbols-1)*SPS), cand: r}
	}
	return best
}

func (d *Demod) offer(b *Burst) {
	keep := d.pend[:0]
	for _, p := range d.pend {
		if p.s1 > b.s0 && b.s1 > p.s0 {
			if p.Score >= b.Score {
				d.pend = append(keep, d.pend[len(keep):]...)
				return
			}
			continue
		}
		keep = append(keep, p)
	}
	d.pend = append(keep, b)
}

func (d *Demod) finalize(n int, out []*Burst) []*Burst {
	keep := d.pend[:0]
	for _, p := range d.pend {
		if float64(n) > p.s1+float64(52*SPS) {
			out = append(out, d.materialize(p))
		} else {
			keep = append(keep, p)
		}
	}
	d.pend = keep
	return out
}

func (d *Demod) refCorr(r *ref, s float64) float64 {
	var acc complex128
	var e2, eA, eB float64
	mid := (r.k0 + r.kEnd) / 2
	prev := cubic(d.z, s+float64((r.k0-1)*SPS))
	for k := r.k0; k <= r.kEnd; k++ {
		cur := cubic(d.z, s+float64(k*SPS))
		v := complex128(cur) * complex(float64(real(prev)), -float64(imag(prev)))
		m2 := real(v)*real(v) + imag(v)*imag(v)
		e2 += m2
		if k <= mid {
			eA += m2
		} else {
			eB += m2
		}
		acc += v * r.rotD[k]
		prev = cur
	}
	n := float64(r.kEnd - r.k0 + 1)
	if e2 < 1e-12 || eA < e2/8 || eB < e2/8 {
		return 0
	}
	if math.Abs(math.Atan2(imag(acc), real(acc))) > maxRot {
		return 0
	}
	return math.Hypot(real(acc), imag(acc)) / math.Sqrt(n*e2)
}

const MaxCFO = 50e3

var maxRot = 2 * math.Pi * MaxCFO / 192000

func wrap(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a <= -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func (d *Demod) extract(r *ref, s, score float64) *Burst {
	const N = l1.BurstSymbols
	rs := make([]complex128, N)
	for k := 0; k < N; k++ {
		rs[k] = complex128(cubic(d.z, s+float64(k*SPS)))
	}
	var acc complex128
	for k := r.k0; k <= r.kEnd; k++ {
		acc += rs[k] * cmplxConj(rs[k-1]) * r.rotD[k]
	}
	w := math.Atan2(imag(acc), real(acc))
	b := &Burst{Phys: r.phys, Dir: r.dir, Score: score}
	b.s0 = float64(d.base) + s
	b.s1 = b.s0 + float64((N-1)*SPS)
	b.T = d.t0 + (float64(d.base)+s)/RateOut
	b.CFO = w * 192000 / (2 * math.Pi)
	if d.CFOHint != nil {
		if h := d.CFOHint(b); h.CFOValid {
			w = h.CFO * 2 * math.Pi / 192000
		}
	}
	for k := range rs {
		rs[k] *= complex(math.Cos(-w*float64(k)), math.Sin(-w*float64(k)))
	}
	var pa complex128
	var amp float64
	for k := 1; k <= r.kEnd; k++ {
		wt := 1 + float64(k)/float64(r.kEnd)
		pa += complex(wt, 0) * rs[k] * r.rotT[k]
		amp += math.Hypot(real(rs[k]), imag(rs[k]))
	}
	phi := math.Atan2(imag(pa), real(pa))
	amp /= float64(r.kEnd)
	ephi := complex(math.Cos(phi), -math.Sin(phi))
	var sig complex128
	for k := 1; k <= r.kEnd; k++ {
		sig += rs[k] * r.rotT[k] * ephi
	}
	A := real(sig) / float64(r.kEnd)
	var nv float64
	for k := 1; k <= r.kEnd; k++ {
		e := rs[k]*r.rotT[k]*ephi - complex(A, 0)
		nv += real(e)*real(e) + imag(e)*imag(e)
	}
	nv /= float64(r.kEnd)
	switch {
	case nv > 0 && A > 0:
		b.SNR = 10 * math.Log10(A*A/nv)
	case A > 0:
		b.SNR = 60
	default:
		b.SNR = -30
	}
	b.Level = amp
	theta := make([]float64, N)
	copy(theta, r.theta)
	ph := phi
	nu := 0.0
	{
		var sx, sy, sxx, sxy, cnt float64
		for k := 1; k <= r.kEnd; k++ {
			e := wrap(math.Atan2(imag(rs[k]), real(rs[k])) - r.theta[k] - phi)
			x := float64(k)
			sx += x
			sy += e
			sxx += x * x
			sxy += x * e
			cnt++
		}
		if den := cnt*sxx - sx*sx; den != 0 {
			slope := (cnt*sxy - sx*sy) / den
			icpt := (sy - slope*sx) / cnt
			ph = phi + icpt + slope*float64(r.kEnd)
			nu = slope
		}
	}
	const ga, gb = 0.12, 0.004
	margin := make([]float64, N)
	alt := make([]float64, N)
	syms := make([]complex64, N)
	for k := 1; k <= r.kEnd; k++ {
		v := rs[k] * complex(math.Cos(-phi), math.Sin(-phi))
		syms[k] = complex64(v / complex(amp, 0))
		margin[k] = 1
	}
	for k := r.kEnd + 1; k < N; k++ {
		ph += nu
		v := rs[k] * complex(math.Cos(-ph), math.Sin(-ph))
		a := math.Atan2(imag(v), real(v))
		bestD, bestE := 0.0, 10.0
		for _, dd := range [4]float64{math.Pi / 4, 3 * math.Pi / 4, -math.Pi / 4, -3 * math.Pi / 4} {
			e := wrap(a - (theta[k-1] + dd))
			if math.Abs(e) < math.Abs(bestE) {
				bestE, bestD = e, dd
			}
		}
		theta[k] = theta[k-1] + bestD
		if bestE >= 0 {
			alt[k] = math.Pi / 2
		} else {
			alt[k] = -math.Pi / 2
		}
		ph += ga * bestE
		nu += gb * bestE
		m := math.Hypot(real(v), imag(v)) / amp
		margin[k] = m * (math.Pi/4 - math.Abs(bestE)) / (math.Pi / 4)
		syms[k] = complex64(v / complex(amp, 0))
	}
	b.Syms = syms
	b.kData = r.kEnd + 1
	b.margin = margin
	b.alt = alt
	b.theta = theta
	b.Coh = make([]uint8, l1.BurstBits)
	b.Diff = make([]uint8, l1.BurstBits)
	b.Rel = make([]float32, l1.BurstBits)
	kb := knownBits(r.phys, r.dir)
	copy(b.Coh, kb)
	copy(b.Diff, kb)
	for i := range kb {
		b.Rel[i] = 9
	}
	for k := r.kEnd + 1; k < N; k++ {
		dd := wrap(theta[k] - theta[k-1])
		x, y := dphiBits(dd)
		b.Coh[2*k], b.Coh[2*k+1] = x, y
		rel := float32(math.Min(margin[k], margin[k-1]))
		b.Rel[2*k], b.Rel[2*k+1] = rel, rel
		dv := rs[k] * cmplxConj(rs[k-1])
		q := dibit(complex64(dv))
		b.Diff[2*k], b.Diff[2*k+1] = q>>1, q&1
	}
	return b
}

func dphiBits(dd float64) (uint8, uint8) {
	var x, y uint8
	if math.Sin(dd) < 0 {
		x = 1
	}
	if math.Cos(dd) < 0 {
		y = 1
	}
	return x, y
}

func cmplxConj(v complex128) complex128 { return complex(real(v), -imag(v)) }

func (d *Demod) Flush() []*Burst {
	out := make([]*Burst, 0, len(d.pend))
	for _, p := range d.pend {
		out = append(out, d.materialize(p))
	}
	d.pend = nil
	return out
}

func (d *Demod) materialize(p *Burst) *Burst {
	if p.cand == nil {
		return p
	}
	return d.extract(p.cand, p.s0-float64(d.base), p.Score)
}

func (b *Burst) Chase(nSym int, try func(bits []uint8) bool) []uint8 {
	if b.theta == nil {
		return nil
	}
	N := len(b.theta)
	idx := make([]int, 0, N)
	for k := b.kData; k < N; k++ {
		idx = append(idx, k)
	}
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0 && b.margin[idx[j]] < b.margin[idx[j-1]]; j-- {
			idx[j], idx[j-1] = idx[j-1], idx[j]
		}
	}
	if nSym > len(idx) {
		nSym = len(idx)
	}
	pick := idx[:nSym]
	th := make([]float64, N)
	out := append([]uint8(nil), b.Coh...)
	masks := make([]int, 0, 1<<nSym)
	for m := 0; m < 1<<nSym; m++ {
		masks = append(masks, m)
	}
	for i := 1; i < len(masks); i++ {
		for j := i; j > 0 && bits.OnesCount(uint(masks[j])) < bits.OnesCount(uint(masks[j-1])); j-- {
			masks[j], masks[j-1] = masks[j-1], masks[j]
		}
	}
	for _, m := range masks {
		copy(th, b.theta)
		for i, k := range pick {
			if m>>i&1 == 1 {
				th[k] += b.alt[k]
			}
		}
		for k := b.kData; k < N; k++ {
			x, y := dphiBits(wrap(th[k] - th[k-1]))
			out[2*k], out[2*k+1] = x, y
		}
		if try(out) {
			return out
		}
	}
	return nil
}

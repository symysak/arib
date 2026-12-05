package dsp

import (
	"math"
	"math/cmplx"

	"github.com/symysak/arib/internal/omn"
	rdsp "github.com/symysak/arib/internal/rcr39qpsk/dsp"
)


const (
	Fs  = 4 * SymbolRate
	sps = 4
	SlotSamples  = SlotSymbols * sps
	FrameSamples = omn.Slots * SlotSamples
	rollOff      = 0.5
	rrcSpan      = 6

	acqRangeHz = 3200.0
	acqStepHz  = 200.0
	acqFrames  = 2
	acqMinScore = 0.25
	acqEvery    = FrameSamples * 5

	trackMinScore = 0.3
	lostSlots     = 16
	timingGain    = 0.3
	cfoGain       = 0.2
	keepSamples   = 2 * FrameSamples
)

type Config struct {
	SampleRate float64
	OffsetHz   float64
	StartSec   float64
}

type Slot struct {
	No      int64
	TimeSec float64
	Tmpl    *Template
	Score   float64
	Soft    []float32
	Ch      Channel
	Resid   float64
	Points  []complex64
	CFOHz   float64
}

type Demod struct {
	cfg   Config
	ddc   *rdsp.DDC
	res   *resampler
	rrc   []float32
	hist  []complex64
	y     []complex64
	yBase int64
	delay float64

	locked   bool
	pos      float64
	slotNo   int64
	cfo      float64
	pRef     float64
	phRef    float64
	lastPh   complex128
	havePh   bool
	misses   int
	nextAcq  int64
	acqCount int
	bb []complex64
}

func New(cfg Config) *Demod {
	d := &Demod{cfg: cfg}
	d.ddc = rdsp.NewDDC(cfg.SampleRate, cfg.OffsetHz, Fs)
	d.res = newResampler(d.ddc.SampleRate(), Fs)
	h := rdsp.RootRaisedCosine(sps, rollOff, rrcSpan)
	d.rrc = make([]float32, len(h))
	for i, v := range h {
		d.rrc[i] = float32(v)
	}
	d.delay = float64(len(h)-1) / 2
	return d
}

func (d *Demod) Locked() bool { return d.locked }

func (d *Demod) CFOHz() float64 { return d.cfo }

func (d *Demod) Acquisitions() int { return d.acqCount }

func (d *Demod) Baseband() []complex64 { return d.bb }

func (d *Demod) BasebandRate() float64 { return d.ddc.SampleRate() }

func (d *Demod) Process(x []complex64) []Slot {
	d.bb = d.ddc.Process(x)
	z := d.res.process(d.bb)
	d.filter(z)
	var out []Slot
	for {
		if !d.locked {
			if !d.acquire() {
				break
			}
			continue
		}
		s, ok := d.track()
		if !ok {
			break
		}
		out = append(out, s)
	}
	d.trim()
	return out
}

func (d *Demod) filter(z []complex64) {
	in := append(d.hist, z...)
	n := len(in) - len(d.rrc) + 1
	if n <= 0 {
		d.hist = in
		return
	}
	for i := 0; i < n; i++ {
		var re, im float32
		for k, h := range d.rrc {
			v := in[i+k]
			re += real(v) * h
			im += imag(v) * h
		}
		d.y = append(d.y, complex(re, im))
	}
	d.hist = append(d.hist[:0], in[n:]...)
}

func (d *Demod) trim() {
	keepFrom := int64(len(d.y)) + d.yBase - keepSamples
	if d.locked {
		keepFrom = min(keepFrom, int64(d.pos)-SlotSamples)
	}
	if drop := keepFrom - d.yBase; drop > 0 && drop <= int64(len(d.y)) {
		d.y = append(d.y[:0], d.y[drop:]...)
		d.yBase += drop
	}
}

func (d *Demod) at(p float64) complex128 {
	i := int64(math.Floor(p))
	f := p - float64(i)
	k := i - d.yBase
	if k < 1 || k+2 >= int64(len(d.y)) {
		return 0
	}
	return cubic(c128(d.y[k-1]), c128(d.y[k]), c128(d.y[k+1]), c128(d.y[k+2]), f)
}

func (d *Demod) rot(p float64) complex128 {
	return cmplx.Rect(1, -(d.phRef + 2*math.Pi*d.cfo*(p-d.pRef)/Fs))
}

func (d *Demod) setCFO(p, hz float64) {
	d.phRef = math.Mod(d.phRef+2*math.Pi*d.cfo*(p-d.pRef)/Fs, 2*math.Pi)
	d.pRef = p
	d.cfo = hz
}

func (d *Demod) corr(p float64, t *Template, withRot bool) (float64, complex128) {
	var c complex128
	var py float64
	for i := 0; i < FixedSymbols; i++ {
		q := p + float64(i*sps)
		v := d.at(q)
		if withRot {
			v *= d.rot(q)
		}
		c += v * cmplx.Conj(t.Sym[i])
		py += sq(v)
	}
	if py == 0 {
		return 0, 0
	}
	var pw float64
	for _, w := range t.Sym {
		pw += sq(w)
	}
	return sq(c) / (py * pw), c
}

func (d *Demod) acquire() bool {
	end := d.yBase + int64(len(d.y))
	need := int64(acqFrames*FrameSamples + 3*SlotSamples + FixedSymbols*sps + 8)
	if int64(len(d.y)) < need || end < d.nextAcq {
		return false
	}
	start := float64(d.yBase + 2)
	var tm [3][2][FixedSymbols]complex128
	var pw float64
	for _, w := range Templates[templateIndex(omn.KindFACCH, 1, false, false)].Sym {
		pw += sq(w)
	}
	bestScore, bestK, bestF := 0.0, 0, 0.0
	for f := -acqRangeHz; f <= acqRangeHz+1; f += acqStepHz {
		for s := 1; s <= 3; s++ {
			for v, super := range []bool{false, true} {
				t := &Templates[templateIndex(omn.KindFACCH, s, super, false)]
				for i := range t.Sym {
					tm[s-1][v][i] = t.Sym[i] * cmplx.Rect(1, 2*math.Pi*f*float64(i*sps)/Fs)
				}
			}
		}
		for k := 0; k < FrameSamples; k += 2 {
			score := 0.0
			for j := 0; j < acqFrames; j++ {
				for s := 1; s <= 3; s++ {
					p := int64(start) + int64(k) + int64(j*FrameSamples+s*SlotSamples) - d.yBase
					best := 0.0
					for v := 0; v < 2; v++ {
						var c complex128
						var py float64
						for i := 0; i < FixedSymbols; i++ {
							y := c128(d.y[p+int64(i*sps)])
							c += y * cmplx.Conj(tm[s-1][v][i])
							py += sq(y)
						}
						if py > 0 {
							best = math.Max(best, sq(c)/(py*pw))
						}
					}
					score += best
				}
			}
			if score > bestScore {
				bestScore, bestK, bestF = score, k, f
			}
		}
	}
	bestScore /= 3 * acqFrames
	if bestScore < acqMinScore {
		d.nextAcq = end + acqEvery
		d.trimTo(end - int64(acqFrames*FrameSamples+3*SlotSamples+FixedSymbols*sps))
		return false
	}
	d.pRef, d.phRef, d.cfo = start, 0, bestF
	p0 := start + float64(bestK)
	var tau float64
	{
		var c [3]float64
		for j := -1; j <= 1; j++ {
			for s := 1; s <= 3; s++ {
				t := d.bestFACCH(s, p0+float64(j)+float64(s*SlotSamples))
				sc, _ := d.corr(p0+float64(j)+float64(s*SlotSamples), t, true)
				c[j+1] += sc
			}
		}
		tau = parabola(c[0], c[1], c[2])
	}
	p0 += tau
	d.setCFO(p0, d.cfo+d.halfCFO(p0))
	d.pos = p0 - float64(FixedStart*sps)
	for d.pos < float64(d.yBase+2) {
		d.pos += FrameSamples
	}
	d.slotNo = 0
	d.locked = true
	d.havePh = false
	d.misses = 0
	d.acqCount++
	return true
}

func (d *Demod) trimTo(p int64) {
	if drop := p - d.yBase; drop > 0 && drop < int64(len(d.y)) {
		d.y = append(d.y[:0], d.y[drop:]...)
		d.yBase += drop
	}
}

func (d *Demod) bestFACCH(s int, p float64) *Template {
	a := &Templates[templateIndex(omn.KindFACCH, s, false, false)]
	b := &Templates[templateIndex(omn.KindFACCH, s, true, false)]
	ca, _ := d.corr(p, a, true)
	cb, _ := d.corr(p, b, true)
	if cb > ca {
		return b
	}
	return a
}

func (d *Demod) halfCFO(p0 float64) float64 {
	const h = FixedSymbols / 2
	var acc complex128
	for s := 1; s <= 3; s++ {
		p := p0 + float64(s*SlotSamples)
		t := d.bestFACCH(s, p)
		var c1, c2 complex128
		for i := 0; i < FixedSymbols; i++ {
			q := p + float64(i*sps)
			v := d.at(q) * d.rot(q) * cmplx.Conj(t.Sym[i])
			if i < h {
				c1 += v
			} else {
				c2 += v
			}
		}
		acc += c2 * cmplx.Conj(c1)
	}
	return cmplx.Phase(acc) / (2 * math.Pi * float64(h*sps) / Fs)
}

func parabola(a, b, c float64) float64 {
	den := a - 2*b + c
	if den >= 0 {
		return 0
	}
	t := 0.5 * (a - c) / den
	return math.Max(-1, math.Min(1, t))
}

func (d *Demod) track() (Slot, bool) {
	end := float64(d.yBase + int64(len(d.y)))
	if d.pos+float64(SlotSamples+3*sps+2) >= end {
		return Slot{}, false
	}
	slot := int(d.slotNo % omn.Slots)
	fp := d.pos + float64(FixedStart*sps)
	var best *Template
	var sc [3]float64
	bestSc := -1.0
	var bestC complex128
	for v := 0; v < 8; v++ {
		t := &Templates[slot*8+v]
		s0, c0 := d.corr(fp, t, true)
		if s0 > bestSc {
			bestSc, best, bestC = s0, t, c0
		}
	}
	sc[1] = bestSc
	sc[0], _ = d.corr(fp-1, best, true)
	sc[2], _ = d.corr(fp+1, best, true)
	out := Slot{No: d.slotNo, TimeSec: d.cfg.StartSec + (d.pos-d.delay)/Fs, Tmpl: best, Score: bestSc, CFOHz: d.cfo}
	if bestSc >= trackMinScore {
		d.misses = 0
		e := parabola(sc[0], sc[1], sc[2])
		if d.havePh {
			dph := cmplx.Phase(bestC * cmplx.Conj(d.lastPh))
			d.setCFO(fp, d.cfo+cfoGain*dph/(2*math.Pi*float64(SlotSamples)/Fs))
		}
		d.lastPh, d.havePh = bestC, true
		r := make([]complex128, SlotSymbols)
		p := d.pos + e
		for k := range r {
			q := p + float64(k*sps)
			r[k] = d.at(q) * d.rot(q)
		}
		soft, ch, res := Detect(r, best)
		out.Soft, out.Ch, out.Resid = soft, ch, res
		if g := sq(ch.G1); g > 0 {
			out.Points = make([]complex64, SlotSymbols)
			for k, v := range r {
				out.Points[k] = complex64(v * cmplx.Conj(ch.G1) / complex(g, 0))
			}
		}
		d.pos += timingGain * e
	} else {
		d.misses++
		d.havePh = false
		if d.misses >= lostSlots {
			d.locked = false
			d.nextAcq = 0
		}
	}
	d.pos += SlotSamples
	d.slotNo++
	return out, true
}

func c128(v complex64) complex128 { return complex(float64(real(v)), float64(imag(v))) }

func cubic(p0, p1, p2, p3 complex128, f float64) complex128 {
	return complex(cubic1(real(p0), real(p1), real(p2), real(p3), f), cubic1(imag(p0), imag(p1), imag(p2), imag(p3), f))
}

func cubic1(p0, p1, p2, p3, f float64) float64 {
	a := -0.5*p0 + 1.5*p1 - 1.5*p2 + 0.5*p3
	b := p0 - 2.5*p1 + 2*p2 - 0.5*p3
	c := -0.5*p0 + 0.5*p2
	return ((a*f+b)*f+c)*f + p1
}

type resampler struct {
	step float64
	pos  float64
	hist []complex64
}

func newResampler(fsIn, fsOut float64) *resampler {
	return &resampler{step: fsIn / fsOut, pos: 1}
}

func (r *resampler) process(x []complex64) []complex64 {
	r.hist = append(r.hist, x...)
	var out []complex64
	for {
		i := int(math.Floor(r.pos))
		if i+2 >= len(r.hist) {
			break
		}
		f := r.pos - float64(i)
		out = append(out, complex64(cubic(c128(r.hist[i-1]), c128(r.hist[i]), c128(r.hist[i+1]), c128(r.hist[i+2]), f)))
		r.pos += r.step
	}
	keep := int(math.Floor(r.pos)) - 1
	if keep > 0 {
		r.hist = append(r.hist[:0], r.hist[keep:]...)
		r.pos -= float64(keep)
	}
	return out
}

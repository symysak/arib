package modem

import "math"

const (
	SPS     = 4
	RateOut = 192000 * SPS
	Alpha   = 0.5
)

func rrc(a float64, sps, span int) []float32 {
	n := 2*span*sps + 1
	h := make([]float64, n)
	var e float64
	for i := range h {
		t := float64(i-span*sps) / float64(sps)
		var v float64
		switch {
		case t == 0:
			v = 1 - a + 4*a/math.Pi
		case math.Abs(math.Abs(4*a*t)-1) < 1e-9:
			v = a / math.Sqrt2 * ((1+2/math.Pi)*math.Sin(math.Pi/(4*a)) + (1-2/math.Pi)*math.Cos(math.Pi/(4*a)))
		default:
			v = (math.Sin(math.Pi*t*(1-a)) + 4*a*t*math.Cos(math.Pi*t*(1+a))) / (math.Pi * t * (1 - (4*a*t)*(4*a*t)))
		}
		h[i] = v
		e += v * v
	}
	out := make([]float32, n)
	s := 1 / math.Sqrt(e)
	for i := range h {
		out[i] = float32(h[i] * s)
	}
	return out
}

type fir struct {
	h    []float32
	hist []complex64
}

func newFIR(h []float32) *fir { return &fir{h: h, hist: make([]complex64, len(h)-1)} }

func (f *fir) run(x []complex64) []complex64 {
	buf := append(f.hist, x...)
	n := len(f.h)
	out := make([]complex64, len(x))
	for i := range x {
		var re, im float32
		w := buf[i : i+n]
		for k, c := range f.h {
			v := w[n-1-k]
			re += c * real(v)
			im += c * imag(v)
		}
		out[i] = complex(re, im)
	}
	f.hist = append(f.hist[:0], buf[len(buf)-(n-1):]...)
	return out
}

type resampler struct {
	fsIn      float64
	step      float64
	half      int
	phase     int
	tab       []float32
	pos       float64
	buf       []complex64
	nco       complex128
	rot       complex128
	n         int
	bypas     bool
	cubicOnly bool
}

func (r *resampler) runCubic(m []complex64) []complex64 {
	r.buf = append(r.buf, m...)
	var out []complex64
	for r.pos+2 < float64(len(r.buf)) {
		out = append(out, cubic(r.buf, r.pos))
		r.pos += r.step
	}
	drop := int(math.Floor(r.pos)) - 1
	if drop > 0 {
		r.buf = append(r.buf[:0], r.buf[drop:]...)
		r.pos -= float64(drop)
	}
	return out
}

func newResampler(fsIn, offHz float64, prefiltered bool) *resampler {
	return newResamplerTo(fsIn, RateOut, offHz, prefiltered)
}

func newResamplerTo(fsIn, fsOut, offHz float64, prefiltered bool) *resampler {
	r := &resampler{fsIn: fsIn, step: fsIn / fsOut, phase: 64, nco: 1}
	w := -2 * math.Pi * offHz / fsIn
	r.rot = complex(math.Cos(w), math.Sin(w))
	if math.Abs(fsIn-fsOut) < 1e-6 {
		r.bypas = true
		return r
	}
	if prefiltered && fsIn > fsOut && fsIn < 1.5*fsOut {
		r.cubicOnly = true
		r.pos = 1
		return r
	}
	fc := 230e3
	if lim := 0.45 * math.Min(fsIn, fsOut); fc > lim {
		fc = lim
	}
	r.half = int(math.Ceil(6 * fsIn / fc))
	if r.half < 4 {
		r.half = 4
	}
	n := 2 * r.half * r.phase
	r.tab = make([]float32, n+1)
	beta := 7.0
	for i := 0; i <= n; i++ {
		x := float64(i-r.half*r.phase) / float64(r.phase)
		t := x / fsIn
		s := 2 * fc / fsIn
		if t != 0 {
			s = math.Sin(2*math.Pi*fc*t) / (math.Pi * t * fsIn)
		}
		u := x / float64(r.half)
		win := 0.0
		if math.Abs(u) <= 1 {
			win = bessel0(beta*math.Sqrt(1-u*u)) / bessel0(beta)
		}
		r.tab[i] = float32(s * win)
	}
	r.pos = float64(r.half)
	r.buf = make([]complex64, 0, 4096)
	return r
}

func bessel0(x float64) float64 {
	s, t := 1.0, 1.0
	for k := 1; k < 40; k++ {
		t *= (x / 2) / float64(k)
		s += t * t
	}
	return s
}

func (r *resampler) mix(x []complex64) []complex64 {
	out := make([]complex64, len(x))
	for i, v := range x {
		out[i] = complex64(complex128(v) * r.nco)
		r.nco *= r.rot
		r.n++
		if r.n&1023 == 0 {
			r.nco /= complex(math.Hypot(real(r.nco), imag(r.nco)), 0)
		}
	}
	return out
}

func (r *resampler) run(x []complex64) []complex64 {
	m := r.mix(x)
	if r.bypas {
		return m
	}
	if r.cubicOnly {
		return r.runCubic(m)
	}
	r.buf = append(r.buf, m...)
	var out []complex64
	for r.pos+float64(r.half) < float64(len(r.buf)) {
		c := int(math.Floor(r.pos))
		frac := r.pos - float64(c)
		var re, im float32
		for k := -r.half + 1; k <= r.half; k++ {
			x := (float64(k) - frac) * float64(r.phase)
			j := x + float64(r.half*r.phase)
			ji := int(j)
			if ji < 0 || ji >= len(r.tab)-1 {
				continue
			}
			f := float32(j - float64(ji))
			h := r.tab[ji]*(1-f) + r.tab[ji+1]*f
			v := r.buf[c+k]
			re += h * real(v)
			im += h * imag(v)
		}
		out = append(out, complex(re, im))
		r.pos += r.step
	}
	drop := int(math.Floor(r.pos)) - r.half - 1
	if drop > 0 {
		r.buf = append(r.buf[:0], r.buf[drop:]...)
		r.pos -= float64(drop)
	}
	return out
}

func cubic(z []complex64, x float64) complex64 {
	i := int(math.Floor(x))
	if i < 1 || i+2 >= len(z) {
		return 0
	}
	t := float32(x - float64(i))
	a, b, c, d := z[i-1], z[i], z[i+1], z[i+2]
	w0 := -t * (t - 1) * (t - 2) / 6
	w1 := (t + 1) * (t - 1) * (t - 2) / 2
	w2 := -(t + 1) * t * (t - 2) / 2
	w3 := (t + 1) * t * (t - 1) / 6
	return complex(w0*real(a)+w1*real(b)+w2*real(c)+w3*real(d), w0*imag(a)+w1*imag(b)+w2*imag(c)+w3*imag(d))
}

type Resample struct{ r *resampler }

func NewResample(fsIn, fsOut float64) *Resample {
	return &Resample{newResamplerTo(fsIn, fsOut, 0, false)}
}

func (r *Resample) Run(x []complex64) []complex64 { return r.r.run(x) }

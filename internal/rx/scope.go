package rx


import (
	"math"
	"math/cmplx"
	"sync"
	"time"
)

const (
	ScopeBins = 2048
	ScopeClip = 0.99
	ScopeHistDB = 3.0
	ScopeHistN  = 20
	scopeEvery  = 200 * time.Millisecond
	scopeFrames = 16
)

type Scope struct {
	TimeMS int64 `json:"time_ms"`
	Seq    int64 `json:"seq"`
	SampleRate float64 `json:"sample_rate"`
	CenterHz   float64 `json:"center_hz"`
	GainDB     float64 `json:"gain_db"`
	AGC        bool    `json:"agc"`
	AvgDB []float32 `json:"avg_db"`
	MaxDB []float32 `json:"max_db"`
	RMSDB   float64 `json:"rms_db"`
	PeakDB  float64 `json:"peak_db"`
	ClipI   float64 `json:"clip_i"`
	ClipQ   float64 `json:"clip_q"`
	Samples int64   `json:"samples"`
	Hist   []float64 `json:"hist"`
	HistDB float64   `json:"hist_db"`
	Clip   float64   `json:"clip_level"`
}

type scope struct {
	last      time.Time
	n, ci, cq int64
	sumSq     float64
	peak      float64
	hist      [ScopeHistN]int64
	edges     [ScopeHistN]float64
	win       []float64
	buf       []complex128

	mu  sync.Mutex
	out Scope
}

func newScope() *scope {
	s := &scope{win: make([]float64, ScopeBins), buf: make([]complex128, ScopeBins)}
	for i := range s.win {
		s.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/ScopeBins)
	}
	for k := range s.edges {
		s.edges[k] = math.Pow(10, -float64(k+1)*ScopeHistDB/20)
	}
	return s
}

func (s *scope) observe(x []complex64, rate, center, gain float64, agc bool) {
	if s == nil || len(x) == 0 {
		return
	}
	for i, v := range x {
		a, b := math.Abs(float64(real(v))), math.Abs(float64(imag(v)))
		m := max(a, b)
		if m > s.peak {
			s.peak = m
		}
		if a >= ScopeClip {
			s.ci++
		}
		if b >= ScopeClip {
			s.cq++
		}
		if i&3 == 0 {
			s.sumSq += a*a + b*b
			k := 0
			for k < ScopeHistN-1 && m < s.edges[k] {
				k++
			}
			s.hist[k]++
		}
	}
	s.n += int64(len(x))
	now := time.Now()
	if now.Sub(s.last) < scopeEvery {
		return
	}
	s.last = now
	out := Scope{TimeMS: now.UnixMilli(), SampleRate: rate, CenterHz: center, GainDB: gain, AGC: agc,
		Samples: s.n, PeakDB: db20(s.peak), HistDB: ScopeHistDB, Clip: ScopeClip, Hist: make([]float64, ScopeHistN)}
	if s.n > 0 {
		sub := float64((s.n + 3) / 4)
		out.RMSDB = db10(s.sumSq / sub)
		out.ClipI, out.ClipQ = float64(s.ci)/float64(s.n), float64(s.cq)/float64(s.n)
		var tot int64
		for _, h := range s.hist {
			tot += h
		}
		for k, h := range s.hist {
			out.Hist[k] = float64(h) / float64(max(tot, 1))
		}
	}
	out.AvgDB, out.MaxDB = s.spectrum(x)
	s.n, s.ci, s.cq, s.sumSq, s.peak = 0, 0, 0, 0, 0
	s.hist = [ScopeHistN]int64{}
	s.mu.Lock()
	out.Seq = s.out.Seq + 1
	s.out = out
	s.mu.Unlock()
}

func (s *scope) spectrum(x []complex64) (avg, mx []float32) {
	acc := make([]float64, ScopeBins)
	peak := make([]float64, ScopeBins)
	frames := 0
	for off := 0; frames < scopeFrames && (off+ScopeBins <= len(x) || frames == 0); off += ScopeBins {
		for i := range s.buf {
			var v complex64
			if off+i < len(x) {
				v = x[off+i]
			}
			s.buf[i] = complex128(v) * complex(s.win[i], 0)
		}
		fft2(s.buf)
		for i, v := range s.buf {
			p := real(v)*real(v) + imag(v)*imag(v)
			acc[i] += p
			peak[i] = max(peak[i], p)
		}
		frames++
	}
	ref := float64(ScopeBins) * float64(ScopeBins) / 4
	avg = make([]float32, ScopeBins)
	mx = make([]float32, ScopeBins)
	for i := 0; i < ScopeBins; i++ {
		j := (i + ScopeBins/2) % ScopeBins
		avg[i] = float32(math.Round(db10(acc[j]/float64(frames)/ref)*10) / 10)
		mx[i] = float32(math.Round(db10(peak[j]/ref)*10) / 10)
	}
	return avg, mx
}

func (s *scope) Snapshot() Scope {
	if s == nil {
		return Scope{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out
}

func db10(p float64) float64 {
	if p <= 1e-20 {
		return -200
	}
	return 10 * math.Log10(p)
}

func db20(a float64) float64 { return db10(a * a) }

func fft2(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for st := 0; st < n; st += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := x[st+k], x[st+k+size/2]*wk
				x[st+k], x[st+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
}

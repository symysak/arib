package server


import (
	"math"
	"sort"

	"github.com/symysak/arib/internal/chanbank"
	"github.com/symysak/arib/internal/rx"
	"github.com/symysak/arib/internal/std-28/modem"
)

const (
	bankMinDecim = 3
	bankOverlap = 8
	bankCutoff = 300e3
	bankTrans  = 200e3

	gateBandHz   = 150e3
	gateWinSec   = 0.25e-3
	gateMarginDB = 4.5
	gateHoldSec  = 3.0
	gateSideDB   = 6.0
	gateSideLoHz = 300e3
	gateSideHiHz = 600e3
	gateWarmSec  = 0.5
	gateTailSec  = 5e-3
)

func (*Standard) NewFront(fsIn float64) rx.Front {
	if b := newBank(fsIn); b != nil {
		return b
	}
	return nil
}

func newBank(fsIn float64) *chanbank.Bank {
	d := chanbank.MaxDecim5(fsIn, modem.RateOut)
	if d < bankMinDecim {
		return nil
	}
	b, err := chanbank.New(chanbank.Spec{FsIn: fsIn, Decim: d, Taps: lowpass(fsIn, bankCutoff, bankTrans), Overlap: bankOverlap})
	if err != nil {
		return nil
	}
	return b
}

func lowpass(fs, cutoff, trans float64) []float64 {
	n := int(math.Ceil(3.3*fs/trans)) | 1
	h := make([]float64, n)
	var sum float64
	mid := float64(n-1) / 2
	for i := range h {
		x := float64(i) - mid
		v := 2 * cutoff / fs
		if x != 0 {
			v = math.Sin(2*math.Pi*cutoff/fs*x) / (math.Pi * x)
		}
		v *= 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/float64(n-1))
		h[i] = v
		sum += v
	}
	for i := range h {
		h[i] /= sum
	}
	return h
}

type half struct {
	h    []float32
	hist []complex64
	ph   int
}

func newHalf() *half {
	t := lowpass(2, 0.5, 0.15)
	h := make([]float32, len(t))
	for i, v := range t {
		if math.Abs(v) > 1e-9 {
			h[i] = float32(v)
		}
	}
	return &half{h: h, hist: make([]complex64, len(h)-1)}
}

func (f *half) process(x []complex64) []complex64 {
	buf := append(f.hist, x...)
	L := len(f.h)
	out := make([]complex64, 0, len(x)/2+1)
	i := f.ph
	for ; i+L <= len(buf); i += 2 {
		var re, im float32
		for k, c := range f.h {
			if c == 0 {
				continue
			}
			v := buf[i+k]
			re += c * real(v)
			im += c * imag(v)
		}
		out = append(out, complex(re, im))
	}
	keep := len(buf) - (L - 1)
	f.ph = i - keep
	f.hist = append(f.hist[:0], buf[keep:]...)
	return out
}

type gate struct {
	floor    float64
	have     bool
	lastHot  float64
	lastGood float64
	start    float64
	pw       []float64
	ps       []float64
	off bool
	skipped, passed, wide int
	wideOK bool
}

func (g *gate) blockEnergy(b *chanbank.Bank, offHz float64, blocks []chanbank.Block) []float64 {
	n, _, l := b.Size()
	df := b.FsIn() / float64(n)
	k0 := int(math.Round(offHz / df))
	half := int(gateBandHz / df)
	win := max(1, int(math.Round(gateWinSec*b.FsIn()/float64(l))))
	sLo, sHi := int(gateSideLoHz/df), int(gateSideHiHz/df)
	band := func(x []complex64, a, b int) float64 {
		var s float64
		for q := a; q <= b; q++ {
			k := ((k0+q)%n + n) % n
			v := x[k] - 0.5*(x[(k+n-1)%n]+x[(k+1)%n])
			s += float64(real(v))*float64(real(v)) + float64(imag(v))*float64(imag(v))
		}
		return s
	}
	e := make([]float64, len(blocks))
	side := make([]float64, len(blocks))
	scale := float64(2*half+1) / float64(2*(sHi-sLo+1))
	for i, blk := range blocks {
		e[i] = band(blk.X, -half, half)
		side[i] = (band(blk.X, -sHi, -sLo) + band(blk.X, sLo, sHi)) * scale
	}
	g.pw, g.ps = g.pw[:0], g.ps[:0]
	for i := 0; i+win <= len(e); i++ {
		var s, t float64
		for j := i; j < i+win; j++ {
			s += e[j]
			t += side[j]
		}
		g.pw = append(g.pw, s)
		g.ps = append(g.ps, t)
	}
	return g.pw
}

func (g *gate) pass(pw []float64, t float64) bool {
	if len(pw) < 5 || g.off {
		return true
	}
	mx, mxNarrow := 0.0, 0.0
	sideK := math.Pow(10, gateSideDB/10)
	for i, v := range pw {
		mx = math.Max(mx, v)
		if g.wideOK || i >= len(g.ps) || v > g.ps[i]*sideK {
			mxNarrow = math.Max(mxNarrow, v)
		}
	}
	sort.Float64s(g.pw)
	p20 := g.pw[len(g.pw)/5]
	if !g.have {
		g.floor, g.have, g.start, g.lastHot, g.lastGood = p20, true, t, -1e9, -1e9
		g.passed++
		return true
	}
	if p20 < g.floor {
		g.floor = p20
	}
	thr := g.floor * math.Pow(10, gateMarginDB/10)
	hot := mxNarrow > thr
	if !hot && mx > thr {
		g.wide++
	}
	if hot {
		g.lastHot = t
		if t-g.lastGood > gateHoldSec {
			g.floor = g.floor*0.95 + p20*0.05
		}
	} else {
		g.floor = g.floor*0.9 + p20*0.1
	}
	open := hot || t-g.start < gateWarmSec || t-g.lastHot < gateHoldSec || t-g.lastGood < gateHoldSec
	if open {
		g.passed++
	} else {
		g.skipped++
	}
	return open
}

package server

import (
	"fmt"
	"io/fs"
	"math"
	"math/cmplx"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/symysak/arib/internal/rx"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/pane"
)

type StdConfig struct {
	LogDir string
	Origin time.Time
	NoIQ bool
	Keys []uint16
	ChaseSym int
	PlayBad bool
	NoFollow bool
}

type Standard struct {
	cfg   StdConfig
	hooks *stdHooks

	mu sync.Mutex
	live map[*Channel]bool
	pend []*followCtx
	tried    map[int]float64
	followNo int64
	add func(mhz float64) error
}

type stdHooks struct {
	opened func(*Channel)
	closed func(c *Channel, dropped bool)
	selected func(id int) bool
	emit func(idx int, ev Event)
	log  func(idx int, level, group, format string, a ...any)
}

func NewStandard(cfg StdConfig) *Standard {
	return &Standard{cfg: cfg, live: map[*Channel]bool{}, tried: map[int]float64{}}
}

func (*Standard) Name() string { return "RCR STD-28（PHS）" }

func (*Standard) Grid() float64 { return l1.Spacing }

func (s *Standard) NewChannel(c rx.ChannelConfig, sink rx.Sink) rx.Channel {
	ch := newChannel(s, c, sink)
	s.mu.Lock()
	s.live[ch] = true
	s.mu.Unlock()
	if s.hooks != nil && s.hooks.opened != nil {
		s.hooks.opened(ch)
	}
	return ch
}

func (s *Standard) gone(c *Channel) {
	s.mu.Lock()
	delete(s.live, c)
	s.mu.Unlock()
}

func (*Standard) NewDetector(c rx.DetectorConfig) rx.Detector {
	if c.FsIn < 3*l1.Spacing {
		return nil
	}
	return newDetector(c.FsIn, c.CenterHz, c.SNRdB)
}

func (*Standard) Routes(*http.ServeMux, func(int) rx.Channel) {}

func (*Standard) Pane() fs.FS { return pane.FS() }


const (
	followTTL = 10.0
	followRetrySec = 30.0
)

type followCtx struct {
	carrier int
	slot    int
	what    string
	fromMHz float64
	wall    float64
	cs, ps  string
	psNum   string
	called  string
	calling string
	key     uint16
	hasKey  bool
	used    bool
}

func (s *Standard) follow(from *Channel, f *followCtx) {
	hz := l1.CarrierHz(f.carrier)
	rec := FollowRec{Idx: from.cfg.ID, TSec: f.wall, FromMHz: from.cfg.MHz, What: f.what, Carrier: f.carrier, MHz: hz / 1e6,
		Slot: f.slot, CS: f.cs, PS: f.ps}
	if f.hasKey {
		rec.Key = fmt.Sprintf("%04X", f.key)
	}
	s.mu.Lock()
	keep := s.pend[:0]
	for _, p := range s.pend {
		if f.wall-p.wall <= followTTL && !p.used {
			keep = append(keep, p)
		}
	}
	s.pend = append(keep, f)
	s.followNo++
	rec.No = s.followNo
	watched := false
	cs, hasCS := csFromHex(f.cs)
	for c := range s.live {
		if c.carrier == f.carrier && c.isWatched() {
			watched = true
			if hasCS {
				c.teachCS(cs)
			}
		}
	}
	add := s.add
	try := false
	switch {
	case hz == 0:
		rec.Result = "キャリア番号が表 3.5 に無い"
	case watched:
		rec.Result = "監視中"
	case s.cfg.NoFollow:
		rec.Result = "足さない（-no-follow）"
	case add == nil:
		rec.Result = "足せない（受信エンジンが無い）"
	default:
		if last, ok := s.tried[f.carrier]; ok && f.wall-last < followRetrySec && f.wall >= last {
			rec.Result = "足そうとした直後"
		} else {
			s.tried[f.carrier] = f.wall
			try = true
		}
	}
	s.mu.Unlock()
	h := s.hooks
	if !try {
		if h != nil && h.emit != nil {
			h.emit(from.cfg.ID, Event{Type: EvFollow, Data: rec})
		}
		return
	}
	go func() {
		mhz := math.Round(hz/1e3) / 1e3
		if err := add(mhz); err != nil {
			rec.Result = "足せない: " + err.Error()
		} else {
			rec.Result = "監視に足した"
		}
		if h != nil {
			if h.emit != nil {
				h.emit(from.cfg.ID, Event{Type: EvFollow, Data: rec})
			}
			if h.log != nil {
				h.log(from.cfg.ID, "info", "station", "%.4f MHz の%sが指すキャリア %d（%.4f MHz）: %s",
					from.cfg.MHz, f.what, f.carrier, mhz, rec.Result)
			}
		}
	}()
}

func (s *Standard) claim(carrier int, wall float64) *followCtx {
	if carrier == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.pend {
		if p.used || p.carrier != carrier {
			continue
		}
		if d := wall - p.wall; d >= -1 && d <= followTTL {
			p.used = true
			return p
		}
	}
	return nil
}

func csFromHex(h string) (l1.CSID, bool) {
	if h == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		return 0, false
	}
	return l1.CSID(v), true
}

func (s *Standard) pendingCS(carrier int) (l1.CSID, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.pend) - 1; i >= 0; i-- {
		if p := s.pend[i]; p.carrier == carrier && !p.used {
			if cs, ok := csFromHex(p.cs); ok {
				return cs, true
			}
		}
	}
	return 0, false
}

func (s *Standard) followedBy(carrier int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.pend) - 1; i >= 0; i-- {
		if p := s.pend[i]; p.carrier == carrier {
			return fmt.Sprintf("%.4f MHz の%sから", p.fromMHz, p.what)
		}
	}
	return ""
}


const (
	detN      = 1024
	detDecay  = 0.97
	detSNRdB  = 6
	detEdge   = 0.45
	detOccHz  = 120e3
	detMaxFFT = 400
)

type detector struct {
	fs, center, snrDB float64
	acc               []float64
	have              bool
	win               []float64
	buf               []complex128
}

func newDetector(fs, center, snr float64) *detector {
	if snr <= 0 {
		snr = detSNRdB
	}
	d := &detector{fs: fs, center: center, snrDB: snr, acc: make([]float64, detN), win: make([]float64, detN), buf: make([]complex128, detN)}
	for i := range d.win {
		d.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(detN))
	}
	return d
}

func (d *detector) Edge() float64 { return d.fs * detEdge }

func (d *detector) Feed(iq []complex64) {
	if len(iq) < detN {
		return
	}
	mx := make([]float64, detN)
	n := 0
	for off := 0; off+detN <= len(iq) && n < detMaxFFT; off += detN {
		for i := 0; i < detN; i++ {
			d.buf[i] = complex128(iq[off+i]) * complex(d.win[i], 0)
		}
		fft(d.buf)
		for i, v := range d.buf {
			if p := real(v)*real(v) + imag(v)*imag(v); p > mx[i] {
				mx[i] = p
			}
		}
		n++
	}
	for i := range d.acc {
		if !d.have || mx[i] > d.acc[i]*detDecay {
			d.acc[i] = mx[i]
		} else {
			d.acc[i] *= detDecay
		}
	}
	d.have = true
}

func (d *detector) band(off float64) float64 {
	bin := d.fs / detN
	half := int(detOccHz / bin)
	c := int(math.Round(off / bin))
	var s float64
	for k := c - half; k <= c+half; k++ {
		s += d.acc[((k%detN)+detN)%detN]
	}
	return s / float64(2*half+1)
}

func (d *detector) Candidates() []float64 {
	if !d.have {
		return nil
	}
	sorted := append([]float64(nil), d.acc...)
	sort.Float64s(sorted)
	floor := sorted[len(sorted)/2]
	if floor <= 0 {
		return nil
	}
	thr := floor * math.Pow(10, d.snrDB/10)
	type cand struct{ off, p float64 }
	var cs []cand
	edge := d.Edge() - detOccHz
	for _, n := range carriersIn(d.center-edge, d.center+edge) {
		off := l1.CarrierHz(n) - d.center
		if p := d.band(off); p >= thr {
			cs = append(cs, cand{off, p})
		}
	}
	sort.Slice(cs, func(a, b int) bool { return cs[a].p > cs[b].p })
	out := []float64{}
	for _, c := range cs {
		out = append(out, c.off)
	}
	return out
}

func carriersIn(lo, hi float64) []int {
	var out []int
	for _, r := range [][2]int{{221, 255}, {1, 82}} {
		for n := r[0]; n <= r[1]; n++ {
			if f := l1.CarrierHz(n); f >= lo && f <= hi {
				out = append(out, n)
			}
		}
	}
	return out
}

func fft(x []complex128) {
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

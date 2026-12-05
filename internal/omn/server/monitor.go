package server

import (
	"context"
	"encoding/binary"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/omn/dsp"
	"github.com/symysak/arib/internal/rec"
	"github.com/symysak/arib/internal/rx"
	"github.com/symysak/arib/internal/webui"
)

type Config struct {
	Engine rx.Config
	LedgerDir string
	NoTSV bool
	NoVoice bool
	AudioTap func(idx int, pcm []int16, rate int)
}

const (
	maxLogs   = 400
	maxRecs   = 200
	maxMsgs   = 3000
	maxCalls  = 500
	maxConsts = 40
)

type Monitor struct {
	cfg Config
	std *Standard
	eng *rx.Wide
	w   *webui.Server
	led *rx.Ledger
	audio *webui.Hub

	mu       sync.Mutex
	meta     Meta
	chans    map[int]*Channel
	logs     []LogLine
	recs     []Rec
	msgs     []MsgRec
	calls    []CallRec
	consts   []ConstRec
	audioSeq map[int]int64
}

func NewMonitor(cfg Config) *Monitor {
	ec := cfg.Engine
	t0, est := timeOrigin(ec.Source)
	if est && ec.Source != "" {
		if nt, ok := netOrigin(ec.Source, iqsrc.Options{SampleRate: ec.SampleRate, Format: ec.Format}, ec.CenterHz, ec.Channels); ok {
			t0, est = nt, false
		}
	}
	m := &Monitor{cfg: cfg, chans: map[int]*Channel{}, audio: webui.NewHub(), audioSeq: map[int]int64{}}
	m.std = NewStandard(StdConfig{LogDir: ec.LogDir, Origin: t0, NoTSV: cfg.NoTSV, NoVoice: cfg.NoVoice, Lossless: !iqsrc.IsNetwork(ec.Source)})
	m.std.hooks = &stdHooks{opened: m.opened, closed: m.closed}
	m.std.audio = m.onAudio
	chans := append([]float64{}, ec.Channels...)
	sort.Float64s(chans)
	codec := CodecStatus()
	if cfg.NoVoice {
		codec = "鳴らさない（-no-voice）"
	}
	m.meta = Meta{
		Input: ec.Source, CenterMHz: ec.CenterHz / 1e6, SampleRate: ec.SampleRate, GainDB: ec.GainDB,
		Channels: chans, LogDir: ec.LogDir, T0WallMS: t0.UnixMilli(), Estimated: est,
		Network: iqsrc.IsNetwork(ec.Source), Scan: ec.Scan.Enabled, System: "omn", SymbolRate: dsp.SymbolRate,
		Codec: codec,
	}
	ec.System = System
	ec.TimeOrigin = t0
	ec.OnStart = m.onStart
	ec.OnEmit = m.onEmit
	if ec.PreS <= 0 {
		ec.PreS = 1
	}
	if ec.MaxLagS <= 0 {
		ec.MaxLagS = 1
	}
	ec.AllowEmpty = true
	var notes []string
	if led, err := rx.OpenLedger(cfg.LedgerDir, GridHz); err != nil {
		notes = append(notes, fmt.Sprintf("台帳を開けませんでした（台帳なしで続けます）: %v", err))
	} else if led != nil {
		m.led = led
		if n := led.Restore(&ec); n > 0 {
			notes = append(notes, fmt.Sprintf("台帳: %d 局を起動時から監視します（%s）", n, led.Path()))
		}
	}
	m.eng = rx.NewWide(m.std, ec)
	for i := 0; i < m.eng.NumInputs(); i++ {
		m.meta.Inputs = append(m.meta.Inputs, InputMeta{ID: fmt.Sprintf("in%d", i), Label: m.eng.InputLabel(i)})
	}
	m.refreshInputs()
	m.w = webui.New(webui.Config{
		Panes:    []fs.FS{m.std.Pane()},
		Snapshot: func() any { s := m.Snapshot(); return Event{Type: EvSnapshot, Idx: -1, Snapshot: &s} },
		Status:   func() any { return m.Snapshot() },
		FileDir:  func() string { return ec.LogDir },
		Control:  monitorControl{Control: webui.WideControl(func() *rx.Wide { return m.eng }), m: m},
		Inputs:   webui.WideInputs(func() *rx.Wide { return m.eng }, m.eng.NumInputs()),
	})
	m.w.Mux().HandleFunc("/ws/audio", func(w http.ResponseWriter, r *http.Request) { m.w.Serve(m.audio, w, r, true) })
	m.std.Routes(m.w.Mux(), m.eng.Channel)
	m.addLog("info", "system", "音声: %s", codec)
	for _, n := range notes {
		m.addLog("info", "system", "%s", n)
	}
	return m
}

func (m *Monitor) refreshInputs() {
	for i := range m.meta.Inputs {
		in := m.eng.Input(i).Status()
		mi := &m.meta.Inputs[i]
		mi.Input, mi.CenterMHz, mi.SampleRate, mi.GainDB, mi.AGC = in.Input, in.CenterHz/1e6, in.SampleRate, in.GainDB, in.AGC
	}
}

func (m *Monitor) metaCopy() Meta {
	mt := m.meta
	mt.Channels = append([]float64{}, m.meta.Channels...)
	mt.Inputs = append([]InputMeta{}, m.meta.Inputs...)
	return mt
}

func (m *Monitor) Handler() http.Handler { return m.w }

func (m *Monitor) Engine() *rx.Wide { return m.eng }

func (m *Monitor) ListenAndServe(ctx context.Context, addr string) error {
	return m.w.ListenAndServe(ctx, addr, func(ctx context.Context) { _ = m.Run(ctx) })
}

func (m *Monitor) Run(ctx context.Context) error {
	kctx, stop := context.WithCancel(ctx)
	defer stop()
	if m.led != nil {
		go m.led.Keep(kctx, m.eng, func(f string, v ...any) { m.addLog("warn", "system", f, v...) })
	}
	err := m.eng.Run(ctx)
	if lerr := m.led.Finish(m.eng); lerr != nil {
		m.addLog("warn", "system", "台帳を書けませんでした: %v", lerr)
	}
	m.setMeta(func(mt *Meta) {
		mt.Finished = true
		for i := range mt.Inputs {
			mt.Inputs[i].Finished = true
		}
	})
	if err != nil {
		m.addLog("error", "system", "受信が止まりました: %v", err)
	} else {
		m.addLog("info", "system", "入力が終端に達しました（画面はこのまま見られます）")
	}
	return err
}

func (m *Monitor) Snapshot() Snapshot {
	m.mu.Lock()
	chans := make([]*Channel, 0, len(m.chans))
	for _, c := range m.chans {
		chans = append(chans, c)
	}
	m.refreshInputs()
	s := Snapshot{Generator: credit.Generator, Meta: m.metaCopy(), Logs: append([]LogLine{}, m.logs...), Recs: append([]Rec{}, m.recs...),
		Ext:      map[string]any{EvMsg: append([]MsgRec{}, m.msgs...), EvCall: append([]CallRec{}, m.calls...), EvConst: append([]ConstRec{}, m.consts...)},
		Stations: []Station{}}
	m.mu.Unlock()
	sort.Slice(chans, func(i, j int) bool { return chans[i].ID() < chans[j].ID() })
	for _, c := range chans {
		s.Stations = append(s.Stations, c.station())
	}
	return s
}

func (m *Monitor) Stations() []Station { return m.Snapshot().Stations }

func (m *Monitor) Messages() []MsgRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MsgRec{}, m.msgs...)
}

func (m *Monitor) Calls() []CallRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CallRec{}, m.calls...)
}

func (m *Monitor) Recs() []Rec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Rec{}, m.recs...)
}


func (m *Monitor) onStart(describe string, rate float64) {
	m.setMeta(func(mt *Meta) { mt.Input, mt.SampleRate = describe, rate })
	m.addLog("info", "system", "受信開始: %s（%.0f Hz）", describe, rate)
}

func trimTo[T any](a []T, n int) []T {
	if len(a) > n {
		return append(a[:0:0], a[len(a)-n:]...)
	}
	return a
}

func upsert[T any](a []T, v T, same func(T) bool, back, limit int) []T {
	for i := len(a) - 1; i >= 0 && i >= len(a)-back; i-- {
		if same(a[i]) {
			a[i] = v
			return a
		}
	}
	return trimTo(append(a, v), limit)
}

func (m *Monitor) onEmit(idx int, ev any) {
	e, ok := ev.(Event)
	if !ok {
		return
	}
	e.Idx = idx
	m.mu.Lock()
	switch {
	case e.Log != nil:
		m.logs = trimTo(append(m.logs, *e.Log), maxLogs)
	case e.Rec != nil:
		r := *e.Rec
		m.recs = upsert(m.recs, r, func(x Rec) bool { return x.Base == r.Base }, len(m.recs), maxRecs)
	case e.Type == EvMsg:
		r := *e.Data.(*MsgRec)
		r.Idx = idx
		back := 0
		if r.Rep > 1 || r.Call != 0 {
			back = len(m.msgs)
		}
		m.msgs = upsert(m.msgs, r, func(x MsgRec) bool { return x.Idx == r.Idx && x.No == r.No }, back, maxMsgs)
	case e.Type == EvCall:
		r := *e.Data.(*CallRec)
		r.Idx = idx
		m.calls = upsert(m.calls, r, func(x CallRec) bool { return x.Idx == r.Idx && x.No == r.No }, len(m.calls), maxCalls)
	case e.Type == EvConst:
		m.consts = trimTo(append(m.consts, *e.Data.(*ConstRec)), maxConsts)
	}
	m.mu.Unlock()
	m.w.Publish(e)
}

func (m *Monitor) onAudio(idx int, pcm []int16, rate int) {
	if m.cfg.AudioTap != nil {
		m.cfg.AudioTap(idx, pcm, rate)
	}
	m.mu.Lock()
	seq := m.audioSeq[idx]
	m.audioSeq[idx] = seq + int64(len(pcm))
	m.mu.Unlock()
	b := make([]byte, 12+2*len(pcm))
	binary.LittleEndian.PutUint64(b[0:8], uint64(seq))
	binary.LittleEndian.PutUint16(b[8:10], uint16(idx))
	binary.LittleEndian.PutUint16(b[10:12], uint16(rate))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[12+2*i:], uint16(v))
	}
	m.audio.Broadcast(b)
}

func (m *Monitor) opened(c *Channel) {
	m.mu.Lock()
	var gone []Station
	for id, o := range m.chans {
		o.mu.Lock()
		stale := !o.watched
		o.mu.Unlock()
		if stale && math.Abs(o.MHz()-c.MHz())*1e6 < GridHz/2 {
			delete(m.chans, id)
			gone = append(gone, Station{Idx: id, MHz: o.MHz()})
		}
	}
	m.chans[c.ID()] = c
	m.meta.Channels = channelList(m.chans)
	meta := m.metaCopy()
	m.mu.Unlock()
	for i := range gone {
		m.w.Publish(Event{Type: EvStationGone, Idx: gone[i].Idx, Station: &gone[i]})
	}
	m.w.Publish(Event{Type: EvMeta, Idx: -1, Meta: &meta})
	m.addLogFor(c.ID(), "info", "system", "%.4f MHz の監視を始めた（オフセット %+.1f kHz）", c.MHz(), c.cfg.OffHz/1e3)
}

func (m *Monitor) closed(c *Channel, dropped bool) {
	if !dropped {
		return
	}
	c.mu.Lock()
	keep := c.st.CRCOK > 0 && !c.forget
	c.mu.Unlock()
	if keep {
		m.addLogFor(c.ID(), "info", "system", "%.4f MHz の監視をやめた（行は残す）", c.MHz())
		return
	}
	m.mu.Lock()
	if m.chans[c.ID()] == c {
		delete(m.chans, c.ID())
	}
	m.meta.Channels = channelList(m.chans)
	meta := m.metaCopy()
	m.mu.Unlock()
	m.w.Publish(Event{Type: EvStationGone, Idx: c.ID(), Station: &Station{Idx: c.ID(), MHz: c.MHz()}})
	m.w.Publish(Event{Type: EvMeta, Idx: -1, Meta: &meta})
	m.addLogFor(c.ID(), "info", "system", "%.4f MHz の監視をやめた", c.MHz())
}

func (m *Monitor) addLog(level, group, format string, a ...any) {
	m.addLogFor(-1, level, group, format, a...)
}

func (m *Monitor) addLogFor(idx int, level, group, format string, a ...any) {
	m.mu.Lock()
	var t float64
	for _, c := range m.chans {
		t = math.Max(t, c.tNow())
	}
	l := LogLine{TSec: t, Idx: idx, Group: group, Level: level, Text: fmt.Sprintf(format, a...)}
	m.logs = trimTo(append(m.logs, l), maxLogs)
	m.mu.Unlock()
	m.w.Publish(Event{Type: EvLog, Idx: idx, Log: &l})
}

func (m *Monitor) setMeta(f func(*Meta)) {
	m.mu.Lock()
	f(&m.meta)
	m.refreshInputs()
	meta := m.metaCopy()
	m.mu.Unlock()
	m.w.Publish(Event{Type: EvMeta, Idx: -1, Meta: &meta})
}

func channelList(chans map[int]*Channel) []float64 {
	out := []float64{}
	for _, c := range chans {
		out = append(out, c.MHz())
	}
	sort.Float64s(out)
	return out
}

type monitorControl struct {
	webui.Control
	m *Monitor
}

func (c monitorControl) Remove(mhz float64) error {
	c.m.mu.Lock()
	for _, ch := range c.m.chans {
		if math.Abs(ch.MHz()-mhz) < 1e-6 {
			ch.mu.Lock()
			ch.forget = true
			ch.mu.Unlock()
		}
	}
	c.m.mu.Unlock()
	return c.Control.Remove(mhz)
}

func (c monitorControl) Tune(hz float64) error {
	if err := c.Control.Tune(hz); err != nil {
		return err
	}
	c.m.setMeta(func(m *Meta) { m.CenterMHz = hz / 1e6 })
	return nil
}

var reSDRSharp = regexp.MustCompile(`(\d{2})-(\d{2})-(\d{2})_(\d{2})-(\d{2})-(\d{4})`)

func timeOrigin(src string) (time.Time, bool) {
	if src == "" || iqsrc.IsNetwork(src) {
		return time.Now(), false
	}
	if n, ok := rec.Parse(src); ok && !n.Time.IsZero() {
		return n.Time, false
	}
	if mm := reSDRSharp.FindStringSubmatch(filepath.Base(src)); mm != nil {
		a := make([]int, 6)
		for i := range a {
			a[i], _ = strconv.Atoi(mm[i+1])
		}
		return time.Date(a[5], time.Month(a[4]), a[3], a[0], a[1], a[2], 0, time.Local), false
	}
	if st, err := os.Stat(src); err == nil {
		return st.ModTime(), true
	}
	return time.Now(), true
}

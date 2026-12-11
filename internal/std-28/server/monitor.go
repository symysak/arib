package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/rec"
	"github.com/symysak/arib/internal/rx"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/webui"
)

type Config struct {
	Engine rx.Config
	LedgerDir string
	Keys     []uint16
	ChaseSym int
	PlayBad  bool
	NoFollow bool
	AudioTap func(idx int, pcm []int16, rate int)
}

const (
	maxLogs    = 400
	maxRecs    = 200
	maxLCCH    = 1000
	maxL3      = 1000
	maxCalls   = 300
	maxFollows = 200
)

type Monitor struct {
	cfg   Config
	std   *Standard
	eng   *rx.Wide
	w     *webui.Server
	audio *webui.Hub
	led   *rx.Ledger

	selected atomic.Int64

	mu       sync.Mutex
	meta     Meta
	chans    map[int]*Channel
	logs     []LogLine
	recs     []Rec
	lcch     []LCCHRec
	l3       []L3Rec
	calls    []CallRec
	follows  []FollowRec
	audioSeq map[int]int64
	listen     map[string]uint16
	listenBy   map[string]*listener
	streamOf   map[string]uint16
	nextStream uint16
	cs   map[string]*CSRec
	csPS map[string]map[string]bool
	cpu  cpuMeter
}

func NewMonitor(cfg Config) *Monitor {
	ec := cfg.Engine
	t0, est := timeOrigin(ec.Source)
	m := &Monitor{cfg: cfg, chans: map[int]*Channel{}, audioSeq: map[int]int64{}, audio: webui.NewHub(),
		listen: map[string]uint16{}, listenBy: map[string]*listener{}, streamOf: map[string]uint16{}, cs: map[string]*CSRec{}, csPS: map[string]map[string]bool{}}
	m.selected.Store(-1)
	m.std = NewStandard(StdConfig{LogDir: ec.LogDir, Origin: t0, NoIQ: ec.NoIQ, Keys: cfg.Keys, ChaseSym: cfg.ChaseSym,
		PlayBad: cfg.PlayBad, NoFollow: cfg.NoFollow})
	m.std.hooks = &stdHooks{opened: m.opened, closed: m.closed, selected: m.isSelected, emit: m.onEmit,
		log: func(idx int, level, group, format string, a ...any) { m.addLogFor(idx, level, group, format, a...) }}
	m.std.add = func(mhz float64) error { return m.eng.Add(mhz, nil) }
	chans := append([]float64{}, ec.Channels...)
	sort.Float64s(chans)
	m.meta = Meta{
		Input: ec.Source, CenterMHz: ec.CenterHz / 1e6, SampleRate: ec.SampleRate, GainDB: ec.GainDB,
		Channels: chans, LogDir: ec.LogDir, T0WallMS: t0.UnixMilli(), Estimated: est,
		Network: iqsrc.IsNetwork(ec.Source), Scan: ec.Scan.Enabled,
		System:     "ARIB RCR STD-28（第二世代コードレス電話 = PHS・自営用）π/4 シフト QPSK 192 ksym/s・300 kHz 間隔",
		SymbolRate: l1.SymbolRate, AudioRate: audioRate, Follow: !cfg.NoFollow, NoIQ: ec.NoIQ,
	}
	ec.System = System
	ec.TimeOrigin = t0
	ec.OnStart = m.onStart
	ec.OnEmit = func(idx int, ev any) {
		if e, ok := ev.(Event); ok {
			m.onEmit(idx, e)
		}
	}
	ec.OnAudio = m.onAudio
	if ec.PreS < 0 {
		ec.PreS = 0
	}
	if ec.MaxLagS <= 0 {
		ec.MaxLagS = 1
	}
	ec.AllowEmpty = true
	var notes []string
	if led, err := rx.OpenLedger(cfg.LedgerDir, l1.Spacing); err != nil {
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
	mux := m.w.Mux()
	mux.HandleFunc("/ws/audio", func(w http.ResponseWriter, r *http.Request) { m.w.Serve(m.audio, w, r, true) })
	mux.HandleFunc("/api/select", m.handleSelect)
	mux.HandleFunc("/api/listen", m.handleListen)
	m.std.Routes(mux, m.eng.Channel)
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

func (m *Monitor) Addr() string { return m.w.Addr() }

func (m *Monitor) ListenAndServe(ctx context.Context, addr string) error {
	return m.w.ListenAndServe(ctx, addr, func(ctx context.Context) { _ = m.Run(ctx) })
}

func (m *Monitor) Run(ctx context.Context) error {
	kctx, stop := context.WithCancel(ctx)
	defer stop()
	if m.led != nil {
		go m.led.Keep(kctx, m.eng, func(f string, v ...any) { m.addLog("warn", "system", f, v...) })
	}
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-kctx.Done():
				return
			case <-t.C:
				m.setMeta(func(mt *Meta) { mt.CPU = m.cpu.percent() })
			}
		}
	}()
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
	m.meta.CPU = m.cpu.percent()
	s := Snapshot{Generator: credit.Generator, Meta: m.metaCopy(), Logs: append([]LogLine{}, m.logs...), Recs: append([]Rec{}, m.recs...),
		Stations: []Station{}, Ext: map[string]any{
			EvLCCH: append([]LCCHRec{}, m.lcch...), EvL3: append([]L3Rec{}, m.l3...),
			EvCall: append([]CallRec{}, m.calls...), EvFollow: append([]FollowRec{}, m.follows...),
			EvCS: m.csList(),
		}}
	m.mu.Unlock()
	sort.Slice(chans, func(i, j int) bool { return chans[i].ID() < chans[j].ID() })
	for _, c := range chans {
		s.Stations = append(s.Stations, c.station())
	}
	return s
}

func (m *Monitor) Stations() []Station { return m.Snapshot().Stations }

func (m *Monitor) LCCH() []LCCHRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]LCCHRec{}, m.lcch...)
}

func (m *Monitor) L3() []L3Rec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]L3Rec{}, m.l3...)
}

func (m *Monitor) Calls() []CallRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CallRec{}, m.calls...)
}

func (m *Monitor) Follows() []FollowRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]FollowRec{}, m.follows...)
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

func (m *Monitor) onEmit(idx int, e Event) {
	e.Idx = idx
	m.mu.Lock()
	switch e.Type {
	case EvLog:
		m.logs = trimTo(append(m.logs, *e.Log), maxLogs)
	case EvRec:
		r := *e.Rec
		hit := false
		for i := len(m.recs) - 1; i >= 0 && i >= len(m.recs)-50; i-- {
			if m.recs[i].Base == r.Base {
				m.recs[i], hit = r, true
				break
			}
		}
		if !hit {
			m.recs = trimTo(append(m.recs, r), maxRecs)
		}
	case EvLCCH:
		r := e.Data.(LCCHRec)
		hit := false
		for i := len(m.lcch) - 1; i >= 0 && i >= len(m.lcch)-200; i-- {
			if m.lcch[i].Idx == r.Idx && m.lcch[i].No == r.No {
				m.lcch[i], hit = r, true
				break
			}
		}
		if !hit {
			m.lcch = trimTo(append(m.lcch, r), maxLCCH)
		}
	case EvL3:
		m.l3 = trimTo(append(m.l3, e.Data.(L3Rec)), maxL3)
	case EvCall:
		r := e.Data.(CallRec)
		hit := false
		for i := len(m.calls) - 1; i >= 0; i-- {
			if m.calls[i].Idx == r.Idx && m.calls[i].No == r.No && m.calls[i].TSec == r.TSec {
				m.calls[i], hit = r, true
				break
			}
		}
		if !hit {
			m.calls = trimTo(append(m.calls, r), maxCalls)
		}
	case EvFollow:
		m.follows = trimTo(append(m.follows, e.Data.(FollowRec)), maxFollows)
	}
	var csEv []CSRec
	switch e.Type {
	case EvLCCH:
		r := e.Data.(LCCHRec)
		if c := m.noteCS(r.CS, r.PS, r.Carrier, r.TSec, r.Ch == "BCCH" || r.Ch == "PCH", r.Radio, false); c != nil {
			csEv = append(csEv, *c)
		}
	case EvCall:
		r := e.Data.(CallRec)
		if c := m.noteCS(r.CS, r.PS, r.Carrier, r.TSec, false, "", r.Open && r.Sync+r.L3 == 1); c != nil {
			csEv = append(csEv, *c)
		}
	case EvStation:
		for _, x := range e.Station.CS {
			if c := m.noteCS(x.CS, "", e.Station.Carrier, x.TSec, false, "", false); c != nil {
				csEv = append(csEv, *c)
			}
		}
	}
	m.mu.Unlock()
	m.w.Publish(e)
	for i := range csEv {
		m.w.Publish(Event{Type: EvCS, Idx: -1, Data: csEv[i]})
	}
}

func (m *Monitor) onAudio(ch, no int, pcm []int16, rate int) {
	if m.cfg.AudioTap != nil {
		m.cfg.AudioTap(ch, pcm, rate)
	}
	m.mu.Lock()
	stream, ok := m.listen[fmt.Sprintf("%d/%d", ch, no)]
	seq := m.audioSeq[int(stream)]
	m.audioSeq[int(stream)] = seq + int64(len(pcm))
	m.mu.Unlock()
	if !ok {
		return
	}
	b := make([]byte, 12+2*len(pcm))
	binary.LittleEndian.PutUint64(b[0:8], uint64(seq))
	binary.LittleEndian.PutUint16(b[8:10], stream)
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
		if stale && math.Abs(o.MHz()-c.MHz())*1e6 < l1.Spacing/2 {
			delete(m.chans, id)
			gone = append(gone, Station{Idx: id, MHz: o.MHz()})
		}
	}
	m.chans[c.ID()] = c
	m.meta.Channels = channelList(m.chans)
	if m.selected.Load() < 0 {
		m.selected.Store(int64(c.ID()))
	}
	meta := m.metaCopy()
	m.mu.Unlock()
	for i := range gone {
		m.w.Publish(Event{Type: EvStationGone, Idx: gone[i].Idx, Station: &gone[i]})
	}
	m.w.Publish(Event{Type: EvMeta, Idx: -1, Meta: &meta})
	use := ""
	if c.carrier > 0 {
		use = fmt.Sprintf("・キャリア %d %s", c.carrier, l1.CarrierUse(c.carrier))
	}
	m.addLogFor(c.ID(), "info", "system", "%.4f MHz の監視を始めた（オフセット %+.1f kHz%s）", c.MHz(), c.cfg.OffHz/1e3, use)
}

func (m *Monitor) closed(c *Channel, dropped bool) {
	if !dropped {
		return
	}
	c.mu.Lock()
	keep := c.st.Good > 0 && !c.forget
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

func (m *Monitor) noteCS(cs, ps string, carrier int, t float64, control bool, radio string, newCall bool) *CSRec {
	id, ok := csFromHex(cs)
	if !ok {
		return nil
	}
	r := m.cs[cs]
	changed := false
	if r == nil {
		r = &CSRec{CS: cs, Text: id.String(), Public: id.Public(), TSec: t, Controls: []int{}, Carriers: []int{}}
		if !id.Public() {
			r.System, r.Add = fmt.Sprintf("%07X", id.SystemCode()), int(id.AdditionalID())
		}
		m.cs[cs] = r
		m.csPS[cs] = map[string]bool{}
		changed = true
	}
	if carrier > 0 && !slices.Contains(r.Carriers, carrier) {
		r.Carriers = append(r.Carriers, carrier)
		slices.Sort(r.Carriers)
		changed = true
	}
	if control && carrier > 0 && !slices.Contains(r.Controls, carrier) {
		r.Controls = append(r.Controls, carrier)
		slices.Sort(r.Controls)
		changed = true
	}
	if radio != "" && radio != r.Radio {
		r.Radio, changed = radio, true
	}
	if ps != "" && !m.csPS[cs][ps] {
		m.csPS[cs][ps] = true
		r.PS = len(m.csPS[cs])
		changed = true
	}
	if newCall {
		r.Calls++
		changed = true
	}
	if t-r.LastTSec >= 1 || changed {
		r.LastTSec = math.Max(r.LastTSec, t)
		cp := *r
		cp.Controls = append([]int{}, r.Controls...)
		cp.Carriers = append([]int{}, r.Carriers...)
		return &cp
	}
	return nil
}

func (m *Monitor) csList() []CSRec {
	out := []CSRec{}
	for _, r := range m.cs {
		cp := *r
		cp.Controls = append([]int{}, r.Controls...)
		cp.Carriers = append([]int{}, r.Carriers...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CS < out[j].CS })
	return out
}

func (m *Monitor) CS() []CSRec {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.csList()
}

func (m *Monitor) handleListen(w http.ResponseWriter, r *http.Request) {
	type item struct {
		Idx    int    `json:"idx"`
		No     int    `json:"no"`
		Stream uint16 `json:"stream"`
	}
	var keys []string
	if r.Method == http.MethodPost {
		var q struct {
			Client string `json:"client"`
			Calls  []item `json:"calls"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q); err != nil {
			http.Error(w, "JSON が読めない: "+err.Error(), http.StatusBadRequest)
			return
		}
		keys = []string{}
		for _, c := range q.Calls {
			keys = append(keys, fmt.Sprintf("%d/%d", c.Idx, c.No))
		}
		m.mu.Lock()
		m.setListen(q.Client, keys, time.Now())
		m.mu.Unlock()
	}
	m.mu.Lock()
	out := []item{}
	add := func(k string, id uint16) {
		var it item
		fmt.Sscanf(k, "%d/%d", &it.Idx, &it.No)
		it.Stream = id
		out = append(out, it)
	}
	if keys != nil {
		for _, k := range keys {
			add(k, m.listen[k])
		}
	} else {
		for k, id := range m.listen {
			add(k, id)
		}
	}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"calls": out})
}

type listener struct {
	keys []string
	at   time.Time
}

const listenTTL = 20 * time.Second

func (m *Monitor) setListen(client string, keys []string, now time.Time) {
	m.listenBy[client] = &listener{keys: keys, at: now}
	next := map[string]uint16{}
	for c, l := range m.listenBy {
		if now.Sub(l.at) > listenTTL {
			delete(m.listenBy, c)
			continue
		}
		for _, k := range l.keys {
			id, ok := m.streamOf[k]
			if !ok {
				m.nextStream++
				if m.nextStream == 0 {
					m.nextStream = 1
				}
				id = m.nextStream
				m.streamOf[k] = id
			}
			next[k] = id
		}
	}
	for k := range m.streamOf {
		if _, ok := next[k]; !ok {
			delete(m.streamOf, k)
		}
	}
	m.listen = next
}

func (m *Monitor) isSelected(id int) bool { return int(m.selected.Load()) == id }

func (m *Monitor) handleSelect(w http.ResponseWriter, r *http.Request) {
	v, err := strconv.Atoi(r.URL.Query().Get("idx"))
	if err != nil {
		http.Error(w, "idx が不正です", http.StatusBadRequest)
		return
	}
	m.selected.Store(int64(v))
	w.WriteHeader(http.StatusNoContent)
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

func timeOrigin(src string) (time.Time, bool) {
	if src == "" || iqsrc.IsNetwork(src) {
		return time.Now(), false
	}
	if n, ok := rec.Parse(src); ok && !n.Time.IsZero() {
		return n.Time, false
	}
	if st, err := os.Stat(src); err == nil {
		return st.ModTime(), true
	}
	return time.Now(), true
}

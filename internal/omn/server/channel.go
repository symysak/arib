package server

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/symysak/arib/internal/omn"
	"github.com/symysak/arib/internal/omn/dsp"
	"github.com/symysak/arib/internal/rec"
	"github.com/symysak/arib/internal/rx"
)

const (
	stationTick = 500 * time.Millisecond
	syncedSec = 1.0
	lockMinCRC = 10
	scoreAvg = 0.05
	msgReemitSec = 5.0
	constEverySec = 0.2
	flagGapSec = 10.0
)

type Channel struct {
	std  *Standard
	cfg  rx.ChannelConfig
	sink rx.Sink
	dm   *dsp.Demod
	inSamples int64
	dmStart   float64

	procSec atomic.Uint64
	procIn  atomic.Uint64
	nSlots  atomic.Int64
	nRead   atomic.Int64
	nCRC    atomic.Int64

	mu      sync.Mutex
	st      Station
	trainAt map[int]int
	lastT   float64
	watched bool
	forget  bool
	lastPub time.Time
	levelDB float64
	haveLv  bool

	msgNo     int64
	runs      [omn.Slots]*msgRun
	setups    [omn.Slots]*setupInfo
	calls     [omn.Slots]callState
	callNo    int64
	constNext float64
	sfBase int64
	lastAcq   int
	noBase    int64
	lastNo    int64
	lastNoT   float64
	haveNo    bool
	tsv       *os.File
	tsvDay    string
	tsvFailed bool
}

type msgRun struct {
	rec      MsgRec
	raw      [omn.DataBytes]byte
	lastEmit float64
	emitted  int
}

type setupInfo struct {
	tsec, last float64
	hex        string
	msg        int64
}

func newChannel(s *Standard, c rx.ChannelConfig, sink rx.Sink) *Channel {
	ch := &Channel{std: s, cfg: c, sink: sink, watched: true, trainAt: map[int]int{}, sfBase: -1}
	ch.dmStart = c.StartSec
	ch.dm = dsp.New(dsp.Config{SampleRate: c.FsIn, OffsetHz: c.OffHz, StartSec: c.StartSec})
	ch.setProc(sink.WallSec(c.StartSec))
	ch.procIn.Store(math.Float64bits(c.StartSec))
	ch.st = Station{Idx: c.ID, MHz: c.MHz, OffsetHz: c.OffHz, Ext: map[string]any{}, SFPos: -1, TalkSlot: -1}
	for t := 1; t <= omn.PollEntries; t++ {
		if t == omn.TrainMissing {
			continue
		}
		ch.trainAt[t] = len(ch.st.Trains)
		ch.st.Trains = append(ch.st.Trains, TrainRec{Train: t, Op: -1})
	}
	for n := range ch.calls {
		ch.calls[n].slot = n
	}
	return ch
}

func (c *Channel) setProc(sec float64) { c.procSec.Store(math.Float64bits(sec)) }

func (c *Channel) tNow() float64 { return math.Float64frombits(c.procSec.Load()) }

func (c *Channel) ID() int { return c.cfg.ID }

func (c *Channel) MHz() float64 { return c.cfg.MHz }


func (c *Channel) Feed(wide []complex64) {
	slots := c.dm.Process(wide)
	c.inSamples += int64(len(wide))
	bb := c.dm.Baseband()
	c.sink.IQ(bb, c.dm.BasebandRate())
	if len(bb) > 0 {
		var p float64
		for _, v := range bb {
			p += float64(real(v))*float64(real(v)) + float64(imag(v))*float64(imag(v))
		}
		if lv := 10 * math.Log10(p/float64(len(bb))+1e-20); !math.IsInf(lv, 0) {
			c.mu.Lock()
			if c.haveLv {
				c.levelDB = 0.8*c.levelDB + 0.2*lv
			} else {
				c.levelDB, c.haveLv = lv, true
			}
			c.mu.Unlock()
		}
	}
	in := c.dmStart + float64(c.inSamples)/c.cfg.FsIn
	c.procIn.Store(math.Float64bits(in))
	now := c.sink.WallSec(in)
	c.setProc(now)
	for _, s := range slots {
		c.slot(s)
	}
	c.checkCalls(now)
	c.publish(false)
}

func (c *Channel) Resync() {
	now := c.tNow()
	for n := range c.calls {
		c.endCall(n, now, "入力を取りこぼした")
	}
	start := c.dmStart + float64(c.inSamples)/c.cfg.FsIn
	if p, ok := c.sink.(rx.Positioner); ok {
		start = math.Max(start, p.InputSec())
	}
	c.dm = dsp.New(dsp.Config{SampleRate: c.cfg.FsIn, OffsetHz: c.cfg.OffHz, StartSec: start})
	c.dmStart, c.inSamples, c.lastAcq = start, 0, 0
	c.setProc(c.sink.WallSec(start))
	for n := range c.runs {
		c.flushRun(n)
	}
	c.mu.Lock()
	c.st.Overflow++
	k := c.st.Overflow
	c.mu.Unlock()
	if k == 1 || k%100 == 0 {
		c.logf("system", "warn", "復号が追いつかず入力を捨てたので捕捉からやり直した（累計 %d 回）", k)
	}
}

func (c *Channel) Lock() (bool, float64, string) {
	read, ok := c.nRead.Load(), c.nCRC.Load()
	score := 0.0
	if read > 0 {
		score = float64(ok) / float64(read)
	}
	return ok >= lockMinCRC, score, fmt.Sprintf("FACCH の CRC OK %d/%d スロット", ok, read)
}

func (c *Channel) Counters() rx.Counters {
	return rx.Counters{Frames: int(c.nRead.Load()), Good: int(c.nCRC.Load()), ProcSec: math.Float64frombits(c.procIn.Load()) - c.cfg.StartSec}
}

func (c *Channel) Summary() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.st
	return fmt.Sprintf("%.4f MHz: スロット %d（読めた %d・FACCH %d・CRC %d）電文 %d・通話 %d・周波数ずれ %+.0f Hz",
		c.cfg.MHz, s.Slots, s.Read, s.FACCH, s.CRCOK, s.Msgs, s.Calls, s.CFOHz)
}

func (c *Channel) State() rx.State {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.st.Recording {
		return rx.StateActive
	}
	return rx.StateIdle
}

func (c *Channel) Snapshot(map[string]any) {}

func (c *Channel) Close(dropped bool) {
	now := c.tNow()
	for n := range c.calls {
		c.endCall(n, now, "監視の終わり")
	}
	for n := range c.runs {
		c.flushRun(n)
	}
	if c.tsv != nil {
		c.tsv.Close()
		c.tsv = nil
	}
	c.mu.Lock()
	if dropped {
		c.watched = false
	}
	c.mu.Unlock()
	c.publish(true)
	if h := c.std.hooks; h != nil && h.closed != nil {
		h.closed(c, dropped)
	}
}


func (c *Channel) slot(s dsp.Slot) {
	wall := c.sink.WallSec(s.TimeSec)
	n := int(s.No % omn.Slots)
	frame := s.No / omn.Slots
	c.nSlots.Add(1)
	c.mu.Lock()
	c.st.Slots++
	ss := &c.st.Slot[n]
	ss.Slots++
	c.st.CFOHz = s.CFOHz
	c.mu.Unlock()
	if s.Soft == nil {
		c.mu.Lock()
		ss.Kind = "-"
		c.mu.Unlock()
		return
	}
	c.nRead.Add(1)
	desc := omn.DescrambleSoft(s.Soft)
	hard := omn.Hard(desc)
	info := omn.ReadSlot(hard)
	kind := s.Tmpl.Kind
	if kind == omn.KindTCH && omn.DecodeFACCH(desc).OK {
		kind = omn.KindFACCH
	}
	if s.Tmpl.Super {
		c.sfBase = frame
	}
	c.mu.Lock()
	c.lastT = wall
	c.st.Read++
	ss.Read++
	ss.Kind = kind.String()
	ss.Call = info.Call()
	ss.Score = (1-scoreAvg)*ss.Score + scoreAvg*s.Score
	c.st.Score = (1-scoreAvg)*c.st.Score + scoreAvg*s.Score
	c.st.Resid = s.Resid
	if c.sfBase >= 0 {
		c.st.SFPos = int(((frame-c.sfBase)%omn.SuperFrames + omn.SuperFrames) % omn.SuperFrames)
	}
	if s.Tmpl.Super {
		c.st.SFTSec = wall
	}
	c.mu.Unlock()
	switch kind {
	case omn.KindFACCH:
		f := omn.DecodeFACCH(desc)
		c.mu.Lock()
		c.st.FACCH++
		ss.FACCH++
		if f.OK {
			c.st.CRCOK++
			ss.CRCOK++
		}
		c.mu.Unlock()
		if f.OK {
			c.nCRC.Add(1)
			c.message(n, frame, wall, omn.ParseMessage(f.Data), f.Errs)
			if c.calls[n].on {
				c.endCall(n, wall, "FACCH に戻った")
			}
		}
	case omn.KindTCH:
		c.mu.Lock()
		ss.TCH++
		c.mu.Unlock()
		c.tch(n, s, wall, desc, hard)
	}
	if len(s.Points) > 0 && wall >= c.constNext {
		c.constNext = wall + constEverySec
		pts := make([]float64, 0, len(s.Points))
		for i := 0; i < len(s.Points); i += 2 {
			v := s.Points[i]
			pts = append(pts, round3(float64(real(v))), round3(float64(imag(v))))
		}
		c.sink.Emit(Event{Type: EvConst, Data: &ConstRec{Idx: c.cfg.ID, TSec: wall, Slot: n, Kind: kind.String(), Score: round3(s.Score), Points: pts}})
	}
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }


func kindOf(t byte) string {
	switch t {
	case omn.TypeIdle:
		return "idle"
	case omn.TypeHead1, omn.TypeHead2:
		return "head"
	case omn.TypePoll:
		return "poll"
	case omn.TypeTime:
		return "time"
	case omn.TypeCallSet:
		return "callset"
	}
	return "other"
}

func (c *Channel) message(n int, frame int64, wall float64, m omn.Message, errs int) {
	if m.Pos >= 0 {
		c.sfBase = frame - int64(m.Pos)
	}
	c.mu.Lock()
	c.st.Slot[n].Type = fmt.Sprintf("%02X", m.Type)
	c.st.LastMsgTSec = wall
	switch m.Type {
	case omn.TypePoll:
		if i, ok := c.trainAt[m.Train]; ok {
			t := &c.st.Trains[i]
			if t.Op != m.Op {
				t.OpTSec = wall
			}
			t.Op, t.OpRaw, t.Flag, t.LastTSec = m.Op, fmt.Sprintf("%02X", m.OpRaw), m.Flag, wall
			t.Polls++
			if m.Flag {
				if t.FlagTSec == 0 || wall-t.FlagTSec > flagGapSec {
					t.FlagOnTSec = wall
				}
				t.FlagTSec = wall
			}
		}
	case omn.TypeTime:
		if !m.Time.IsZero() {
			c.st.NetTime = m.Time.Format("2006-01-02 15:04:05")
			c.st.NetTimeTSec = wall
		}
	}
	c.mu.Unlock()

	if r := c.runs[n]; r != nil && r.raw == m.Raw {
		r.rec.Rep++
		r.rec.LastTSec = wall
		if wall-r.lastEmit >= msgReemitSec {
			c.emitRun(r, wall)
		}
		if su := c.setups[n]; su != nil && m.Type == omn.TypeCallSet && su.msg == r.rec.No {
			su.last = wall
		}
		return
	}
	c.flushRun(n)
	c.msgNo++
	rec := MsgRec{No: c.msgNo, Idx: c.cfg.ID, MHz: c.cfg.MHz, TSec: wall, LastTSec: wall, Rep: 1, Slot: n, Type: fmt.Sprintf("%02X", m.Type),
		Kind: kindOf(m.Type), Label: omn.TypeName(m.Type), Text: m.Text(), Hex: m.Hex(), Pos: m.Pos, Errs: errs}
	if m.Type == omn.TypeCallSet {
		c.setups[n] = &setupInfo{tsec: wall, last: wall, hex: rec.Hex, msg: rec.No}
		c.logf("call", "info", "ST#%d 呼の設定 %s", n, rec.Hex)
	}
	r := &msgRun{rec: rec, raw: m.Raw}
	c.runs[n] = r
	c.emitRun(r, wall)
	c.mu.Lock()
	c.st.Msgs++
	c.mu.Unlock()
	if m.Type != omn.TypeIdle {
		c.writeTSV(rec)
	}
	if cs := &c.calls[n]; cs.on {
		c.sink.RecNote(n, fmt.Sprintf("msg %.3f ST#%d %s | %s", wall, n, rec.Text, rec.Hex))
	}
}

func (c *Channel) emitRun(r *msgRun, wall float64) {
	r.lastEmit, r.emitted = wall, r.rec.Rep
	rec := r.rec
	c.sink.Emit(Event{Type: EvMsg, Data: &rec})
}

func (c *Channel) flushRun(n int) {
	r := c.runs[n]
	if r == nil {
		return
	}
	if r.rec.Rep != r.emitted {
		c.emitRun(r, r.rec.LastTSec)
	}
	c.runs[n] = nil
}

func (c *Channel) writeTSV(r MsgRec) {
	if c.std.cfg.LogDir == "" || c.std.cfg.NoTSV || c.tsvFailed {
		return
	}
	at := c.std.cfg.Origin.Add(time.Duration(r.TSec * float64(time.Second)))
	day := at.Format("2006-01-02")
	if c.tsv == nil || c.tsvDay != day {
		if c.tsv != nil {
			c.tsv.Close()
			c.tsv = nil
		}
		path := rec.DataLog(rec.SystemDir(c.std.cfg.LogDir, System), at, c.cfg.MHz)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			c.tsvFailed = true
			c.logf("record", "warn", "電文の TSV を書けない: %v", err)
			return
		}
		fh, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			c.tsvFailed = true
			c.logf("record", "warn", "電文の TSV を書けない: %v", err)
			return
		}
		if st, err := fh.Stat(); err == nil && st.Size() == 0 {
			fmt.Fprintln(fh, "# 時刻\tST\t種類\t位置\t中身\t本体")
		}
		c.tsv, c.tsvDay = fh, day
	}
	pos := "-"
	if r.Pos >= 0 {
		pos = fmt.Sprintf("%d", r.Pos)
	}
	fmt.Fprintf(c.tsv, "%s\t%d\t%s\t%s\t%s\t%s\n", at.Format("15:04:05.000"), r.Slot, r.Type, pos, strings.ReplaceAll(r.Text, "\t", " "), r.Hex)
}


func (c *Channel) logf(group, level, format string, a ...any) {
	text := fmt.Sprintf(format, a...)
	c.sink.Log("%.4f MHz: %s", c.cfg.MHz, text)
	l := LogLine{TSec: c.tNow(), Idx: c.cfg.ID, Group: group, Level: level, Text: text}
	c.sink.Emit(Event{Type: EvLog, Log: &l})
}

func (c *Channel) station() Station {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.tNow()
	s := c.st
	s.Trains = append([]TrainRec(nil), c.st.Trains...)
	s.Watched = c.watched
	s.Synced = s.Read > 0 && now-c.lastT <= syncedSec
	if c.haveLv {
		lv := c.levelDB
		s.LevelDB = &lv
	}
	s.LastTSec = math.Max(c.lastT, now)
	s.Ext = map[string]any{"talking": s.Talking}
	if s.NetTime != "" {
		s.Note = "網の時刻 " + s.NetTime[11:]
	}
	return s
}

func (c *Channel) publish(force bool) {
	now := time.Now()
	if !force && now.Sub(c.lastPub) < stationTick {
		return
	}
	c.lastPub = now
	c.mu.Lock()
	c.st.Locked, c.st.Acq = c.dm.Locked(), c.dm.Acquisitions()
	c.mu.Unlock()
	st := c.station()
	c.sink.Emit(Event{Type: EvStation, Station: &st})
}

func (c *Channel) relName(base string) string {
	if c.std.cfg.LogDir == "" {
		return base
	}
	return rec.Rel(c.std.cfg.LogDir, base)
}

func (c *Channel) wallAt(sec float64) string {
	return c.std.cfg.Origin.Add(time.Duration(sec * float64(time.Second))).Format("2006-01-02T15:04:05.000Z07:00")
}

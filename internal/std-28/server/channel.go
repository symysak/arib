package server

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/symysak/arib/internal/chanbank"
	"github.com/symysak/arib/internal/rec"
	"github.com/symysak/arib/internal/rx"
	"github.com/symysak/arib/internal/std-28/decoder"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/l2"
	"github.com/symysak/arib/internal/std-28/lcch"
	"github.com/symysak/arib/internal/std-28/modem"
	"github.com/symysak/arib/internal/vocoder/g726"
	"github.com/symysak/arib/internal/wavio"
)

const (
	stationTick = 200 * time.Millisecond
	constTick = 200 * time.Millisecond
	lockMinGood = 3
	weakScore = 0.6
	weakSNR = 3.0
	badShowSNR = 8.0
	confirmSec = 0.5
	badVoiceSec = 0.2
	maxSlotBuf = 4000
	syncedSec = 2.0
	repeatSec = 30.0
	recTailSec = 0.5
	audioRate = 8000
)

type Channel struct {
	std     *Standard
	cfg     rx.ChannelConfig
	sink    rx.Sink
	carrier int

	dm  *modem.Demod
	dec *decoder.Decoder
	ddc *recDDC
	bank  *chanbank.Bank
	bch   *chanbank.Channel
	half  *half
	gate  *gate
	tail  []complex64
	gated bool
	rate, off float64
	posBase, dmBase, decBase float64
	pos                      int64
	needBase                 bool
	csIn                     chan l1.CSID
	calls                    [4]*call
	slotBuf                  []SlotRec
	lastWeak                 bool
	pend                     [4]float64
	nextNo                   int
	lastFrame                [8]*l2.Frame
	directT                  float64
	lastPub                  time.Time
	lastCon                  time.Time
	seen                     map[string]*lcchSeen
	lcchNo                   int64
	l3No                     int64

	nAll, nGood atomic.Int64
	wallNow     atomic.Uint64
	inNow       atomic.Uint64

	mu      sync.Mutex
	st      Station
	cs      map[string]*CSSeen
	cfoAvg  float64
	snrAvg  float64
	avgN    float64
	lastOK  float64
	level   *float64
	watched bool
	forget  bool
}

type lcchSeen struct {
	t   float64
	rec *LCCHRec
}

func newChannel(s *Standard, c rx.ChannelConfig, sink rx.Sink) *Channel {
	ch := &Channel{std: s, cfg: c, sink: sink, watched: true, seen: map[string]*lcchSeen{}, cs: map[string]*CSSeen{}}
	ch.carrier = l1.CarrierOf(c.MHz * 1e6)
	ch.st = Station{Idx: c.ID, MHz: c.MHz, OffsetHz: c.OffHz, Carrier: ch.carrier, Use: l1.CarrierUse(ch.carrier),
		Methods: map[string]int{}, Follow: s.followedBy(ch.carrier)}
	for i := range ch.st.Slots {
		ch.st.Slots[i] = SlotState{Slot: i, Dir: l1.Down.String()}
		if i >= 4 {
			ch.st.Slots[i].Dir = l1.Up.String()
		}
	}
	ch.csIn = make(chan l1.CSID, 16)
	ch.rate, ch.off = c.FsIn, c.OffHz
	if b, ok := c.Front.(*chanbank.Bank); ok && b != nil {
		ch.bank, ch.bch, ch.gate, ch.needBase = b, b.Channel(c.OffHz), &gate{}, true
		ch.rate, ch.off = b.OutRate(), 0
		if !s.cfg.NoIQ {
			ch.half = newHalf()
		}
	} else if !s.cfg.NoIQ {
		ch.ddc = newRecDDC(c.FsIn, c.OffHz)
	}
	ch.posBase = c.StartSec
	ch.newDecoder(c.StartSec)
	ch.restartDemod(c.StartSec)
	if cs, ok := s.pendingCS(ch.carrier); ok {
		ch.dec.AddCSID(cs)
	}
	return ch
}

func (c *Channel) newDecoder(inSec float64) {
	cfg := decoder.Config{ChaseSym: c.std.cfg.ChaseSym, Keys: c.std.cfg.Keys, PlayBad: c.std.cfg.PlayBad,
		NewVoice: func() decoder.VoiceDecoder { return g726.NewDecoder(4) }}
	c.dec = decoder.New(cfg)
	for _, k := range c.std.cfg.Keys {
		c.dec.SetKey(-1, k)
	}
	c.decBase = inSec
}

func (c *Channel) restartDemod(inSec float64) {
	if c.bch != nil {
		c.dm = modem.NewChannelized(c.rate)
	} else {
		c.dm = modem.New(c.rate, c.off)
	}
	c.dm.CFOHint = func(b *modem.Burst) modem.Hint {
		bb := *b
		bb.T += c.dmBase - c.decBase
		return c.dec.CFOHint(&bb)
	}
	c.dmBase = inSec
	c.setNow()
}

func (c *Channel) setNow() {
	in := c.posBase + float64(c.pos)/c.rate
	c.inNow.Store(math.Float64bits(in))
	c.wallNow.Store(math.Float64bits(c.sink.WallSec(in)))
}

func (c *Channel) tIn() float64  { return math.Float64frombits(c.inNow.Load()) }
func (c *Channel) tNow() float64 { return math.Float64frombits(c.wallNow.Load()) }

func (c *Channel) ID() int { return c.cfg.ID }

func (c *Channel) MHz() float64 { return c.cfg.MHz }

func (c *Channel) isWatched() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.watched
}


func (c *Channel) Feed(wide []complex64) {
	c.drainCS()
	if c.ddc != nil {
		c.sink.IQ(c.ddc.Process(wide), c.ddc.fsOut)
	} else if c.pos == 0 {
		c.sink.IQ(nil, recIQRate)
	}
	bs := c.dm.Feed(wide)
	c.pos += int64(len(wide))
	c.setNow()
	c.bursts(bs)
	c.after(false)
}

func (c *Channel) FeedFront(_ []complex64, prep any) {
	p, ok := prep.(chanbank.Prepared)
	if !ok || c.bch == nil || p.Bank != c.bank || len(p.Blocks) == 0 {
		return
	}
	c.drainCS()
	if c.needBase {
		n, _, l := c.bank.Size()
		in := float64(p.Blocks[0].Start+int64(n-l)) / c.bank.FsIn()
		c.posBase, c.pos, c.needBase = in, 0, false
		c.dmBase, c.decBase = in, in
		c.restartDemod(in)
	}
	t := c.posBase + float64(c.pos)/c.rate
	_, _, l := c.bank.Size()
	nOut := len(p.Blocks) * l / c.bankDecim()
	open := c.gate.pass(c.gate.blockEnergy(c.bank, c.cfg.OffHz, p.Blocks), t)
	if !open {
		if c.half != nil {
			c.sink.IQ(make([]complex64, nOut/2), c.rate/2)
		} else if c.pos == 0 {
			c.sink.IQ(nil, c.rate/2)
		}
		nb := min(len(p.Blocks), int(math.Ceil(gateTailSec*c.rate/float64(l/c.bankDecim())))+1)
		c.tail = append(c.tail[:0], c.bch.Process(p.Blocks[len(p.Blocks)-nb:])...)
		c.gated = true
		c.pos += int64(nOut)
		c.setNow()
		c.after(false)
		return
	}
	x := c.bch.Process(p.Blocks)
	if c.half != nil {
		c.sink.IQ(c.half.process(x), c.rate/2)
	} else if c.pos == 0 {
		c.sink.IQ(nil, c.rate/2)
	}
	if c.gated {
		c.gated = false
		c.restartDemod(t - float64(len(c.tail))/c.rate)
		c.bursts(c.dm.Feed(c.tail))
	}
	bs := c.dm.Feed(x)
	c.pos += int64(len(x))
	c.setNow()
	c.bursts(bs)
	c.after(false)
}

func (c *Channel) bankDecim() int { return int(math.Round(c.bank.FsIn() / c.bank.OutRate())) }

func (c *Channel) drainCS() {
	for {
		select {
		case cs := <-c.csIn:
			c.dec.AddCSID(cs)
		default:
			return
		}
	}
}

func (c *Channel) teachCS(cs l1.CSID) {
	select {
	case c.csIn <- cs:
	default:
	}
}

func (c *Channel) Resync() {
	in := c.tIn()
	if p, ok := c.sink.(rx.Positioner); ok {
		in = max(in, p.InputSec())
	}
	c.endAll("取りこぼし（仕切り直し）")
	c.posBase, c.pos = in, 0
	c.newDecoder(in)
	c.restartDemod(in)
	c.gated, c.tail = false, c.tail[:0]
	if c.bank != nil {
		c.needBase = true
	}
	c.mu.Lock()
	c.st.Overflows++
	n := c.st.Overflows
	c.mu.Unlock()
	if n == 1 || n%100 == 0 {
		c.logf("system", "warn", "復号が追いつかず入力を捨てたので仕切り直した（累計 %d 回）", n)
	}
}

func (c *Channel) Lock() (bool, float64, string) {
	n, g := c.nAll.Load(), c.nGood.Load()
	score := 0.0
	if n > 0 {
		score = float64(g) / float64(n)
	}
	label := fmt.Sprintf("CRC OK %d/%d バースト", g, n)
	c.mu.Lock()
	for k := range c.cs {
		label += "・CS-ID " + k
		break
	}
	c.mu.Unlock()
	return g >= lockMinGood, score, label
}

func (c *Channel) Counters() rx.Counters {
	return rx.Counters{Frames: int(c.nAll.Load()), Good: int(c.nGood.Load()), ProcSec: c.tIn() - c.cfg.StartSec}
}

func (c *Channel) NominalMHz() (float64, bool) {
	c.mu.Lock()
	cfo, n := c.cfoAvg, c.avgN
	c.mu.Unlock()
	if n < 1 || c.nGood.Load() < lockMinGood {
		return 0, false
	}
	k := l1.CarrierOf(c.cfg.MHz*1e6 + cfo)
	if k == 0 {
		return 0, false
	}
	return l1.CarrierHz(k) / 1e6, true
}

func (c *Channel) Summary() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cs []string
	for k := range c.cs {
		cs = append(cs, k)
	}
	return fmt.Sprintf("%.4f MHz（キャリア %d）: バースト %d（CRC OK %d）CS-ID %s 通話 %d 本", c.cfg.MHz, c.carrier,
		c.st.Bursts, c.st.Good, strings.Join(cs, ","), c.st.Calls)
}

func (c *Channel) State() rx.State {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.st.Active > 0:
		return rx.StateActive
	case c.st.Control:
		return rx.StateControl
	}
	return rx.StateIdle
}

func (c *Channel) Snapshot(ext map[string]any) { ext["std28"] = c.station() }

func (c *Channel) Close(dropped bool) {
	if !dropped {
		c.bursts(c.dm.Flush())
		c.endAll("終端")
	} else {
		c.endAll("監視終了")
	}
	c.mu.Lock()
	if dropped {
		c.watched = false
	}
	c.mu.Unlock()
	c.std.gone(c)
	c.publish(true)
	if h := c.std.hooks; h != nil && h.closed != nil {
		h.closed(c, dropped)
	}
}


func dirText(d l1.Dir) string { return d.String() }

func physText(p l1.Phys) string {
	if p == l1.PhysControl {
		return "制御"
	}
	return "通信"
}

func (c *Channel) selected() bool {
	h := c.std.hooks
	return h == nil || h.selected == nil || h.selected(c.cfg.ID)
}

func (c *Channel) bursts(bs []*modem.Burst) {
	for _, b := range bs {
		b.T += c.dmBase - c.decBase
		if b.SNR < weakSNR {
			c.mu.Lock()
			c.st.Weak++
			c.mu.Unlock()
			continue
		}
		for _, e := range c.dec.Burst(b) {
			c.event(e)
		}
	}
}

func (c *Channel) event(e decoder.Event) {
	in := c.decBase + e.T
	wall := c.sink.WallSec(in)
	switch e.Kind {
	case decoder.EvSlot:
		c.onSlot(e, in, wall)
	case decoder.EvLCCH:
		if e.LCCH != nil {
			c.onLCCH(e, wall, e.LCCH.Name, e.LCCH.Text(), lcchFields(e.LCCH), e.LCCH.Notes, e.LCCH.Octets, int(e.LCCH.Type))
		}
	case decoder.EvDirect:
		if e.Direct != nil {
			m := e.Direct
			f := []Field{{"LCH 種別", m.LCH}, {"プロトコル", m.Proto}, {"情報種別", m.Info}, {"版", m.Version},
				{"送信局 PS 呼出番号", fmt.Sprint(m.FromNum)}, {"システム／グループ呼出符号", fmt.Sprintf("%08X", m.System)},
				{"対向局 PS 呼出番号", fmt.Sprint(m.ToNum)}, {"送信局 PS-ID", m.From.String()}}
			c.directT = in
			c.onLCCH(e, wall, m.Name, m.Text(), f, nil, nil, int(m.Type))
		}
	case decoder.EvL2:
		if e.Frame != nil {
			c.lastFrame[e.Slot] = e.Frame
		}
	case decoder.EvL3:
		if e.L3 != nil {
			c.onL3(e, wall)
		}
	case decoder.EvKey:
		if cl := c.calls[e.Pair]; cl != nil {
			cl.key, cl.hasKey = e.Key, true
			cl.rec.Key, cl.rec.KeyFrom = fmt.Sprintf("%04X", e.Key), "推定（"+strings.TrimSuffix(strings.TrimPrefix(e.Text, fmt.Sprintf("簡易秘話の鍵 %04X を", e.Key)), "当てた")+"）"
			c.emitCall(cl)
		}
		c.logf("call", "info", "%.4f MHz 組 %d: %s", c.cfg.MHz, e.Pair, e.Text)
	case decoder.EvKeyDrop:
		if cl := c.calls[e.Pair]; cl != nil {
			cl.hasKey = false
			c.emitCall(cl)
		}
		c.logf("call", "info", "%.4f MHz 組 %d: %s", c.cfg.MHz, e.Pair, e.Text)
	case decoder.EvVoice:
		if cl := c.calls[e.Pair]; cl != nil && len(e.PCM) > 0 && !c.lastWeak && (e.Text == "" || in-cl.lastGood <= badVoiceSec) {
			cl.addVoice(e.Slot, in, e.PCM)
		}
	}
}

func (c *Channel) onSlot(e decoder.Event, in, wall float64) {
	b := e.Burst
	good := e.Method != decoder.MethodNone
	c.lastWeak = !good && (b.Score < weakScore || b.SNR < badShowSNR)
	if c.lastWeak {
		c.mu.Lock()
		c.st.Weak++
		c.mu.Unlock()
		return
	}
	c.nAll.Add(1)
	if good {
		c.nGood.Add(1)
	}
	ch := ""
	if good && e.L1 != nil {
		ch = e.L1.Channel.String()
	}
	var cs, ps string
	if good && e.L1 != nil {
		switch e.L1.Channel {
		case l1.ChBCCH, l1.ChPCH, l1.ChSCCH, l1.ChSync:
			id, p, hasPS := e.L1.IDs()
			cs = id.Hex()
			if hasPS {
				ps = p.String()
			}
			c.noteCS(id, wall)
		}
	}
	isCall := good && e.L1 != nil && (b.Phys == l1.PhysTraffic || e.L1.Channel == l1.ChSync)
	cl := c.calls[e.Pair]
	if isCall && cl == nil && c.confirm(e.Pair, in, e.L1.Channel == l1.ChSync) {
		cl = c.startCall(e.Pair, in, wall)
	}
	if isCall && cl != nil {
		cl.lastGood = in
		if e.L1.Channel == l1.ChSync {
			cl.rec.Sync++
			if cs != "" {
				cl.rec.CS = cs
			}
			if ps != "" {
				cl.rec.PS = ps
			}
		}
		if e.L1.Channel == l1.ChFACCH {
			cl.rec.FACCH++
		}
	}
	if cl != nil {
		cl.rec.Methods[e.Method.String()]++
		if good {
			cl.addSNR(e.Dir, b.SNR, b.CFO, wall)
		}
	}
	if cl != nil && b.Phys == l1.PhysTraffic {
		switch {
		case e.Dir == l1.Down && good:
			cl.rec.DownOK++
		case e.Dir == l1.Down:
			cl.rec.DownBad++
		case good:
			cl.rec.UpOK++
		default:
			cl.rec.UpBad++
		}
	}
	callNo := 0
	if cl != nil {
		callNo = cl.rec.No
	}
	lv := 20 * math.Log10(math.Max(b.Level, 1e-9))
	c.mu.Lock()
	c.st.Bursts++
	c.st.Methods[e.Method.String()]++
	s := &c.st.Slots[e.Slot]
	s.Phys, s.Method, s.SNR, s.CFO, s.Level, s.TSec = physText(b.Phys), e.Method.String(), b.SNR, b.CFO, lv, wall
	s.N++
	s.Ch = ch
	if good {
		c.st.Good++
		s.OK++
		if cs != "" {
			s.CS, s.PS = cs, ps
		}
		if ch == l1.ChBCCH.String() || ch == l1.ChPCH.String() {
			c.st.Control = true
		}
		c.cfoAvg = c.cfoAvg*0.95 + b.CFO
		c.snrAvg = c.snrAvg*0.95 + b.SNR
		c.avgN = c.avgN*0.95 + 1
		c.lastOK = wall
		c.level = &lv
		if c.gate != nil {
			c.gate.lastGood = in
		}
	}
	c.mu.Unlock()
	if !c.selected() {
		return
	}
	if len(c.slotBuf) >= maxSlotBuf {
		c.slotBuf = c.slotBuf[:0]
	}
	c.slotBuf = append(c.slotBuf, SlotRec{Idx: c.cfg.ID, TSec: wall, Slot: e.Slot, Pair: e.Pair, Dir: dirText(e.Dir),
		Phys: physText(b.Phys), Ch: ch, Method: e.Method.String(), SNR: b.SNR, CFO: b.CFO, Score: b.Score, Call: callNo})
	if good && len(b.Syms) > 0 && time.Since(c.lastCon) >= constTick {
		c.lastCon = time.Now()
		pts := make([]float32, 0, 2*len(b.Syms))
		for _, v := range b.Syms {
			pts = append(pts, real(v), imag(v))
		}
		c.sink.Emit(Event{Type: EvConst, Data: ConstRec{Idx: c.cfg.ID, TSec: wall, Slot: e.Slot, Ch: ch, Method: e.Method.String(), Points: pts}})
	}
}

func (c *Channel) noteCS(id l1.CSID, wall float64) {
	k := id.Hex()
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.cs[k]
	if s == nil {
		s = &CSSeen{CS: k, Text: id.String(), Public: id.Public()}
		c.cs[k] = s
	}
	s.N++
	s.TSec = wall
}

func lcchFields(m *lcch.Message) []Field {
	out := make([]Field, 0, len(m.Fields))
	for _, f := range m.Fields {
		out = append(out, Field{f.Name, f.Value})
	}
	return out
}

func assignRec(carrier, slot int, what string) *AssignRec {
	return &AssignRec{Carrier: carrier, MHz: l1.CarrierHz(carrier) / 1e6, Slot: slot, What: what}
}

func (c *Channel) onLCCH(e decoder.Event, wall float64, name, text string, fields []Field, notes []string, oct []byte, typ int) {
	r := LCCHRec{Idx: c.cfg.ID, MHz: c.cfg.MHz, Carrier: c.carrier, TSec: wall, Slot: e.Slot, Dir: dirText(e.Dir), Ch: "?",
		Method: e.Method.String(), Type: typ, Name: name, Text: text, Fields: fields, Notes: notes, Hex: fmt.Sprintf("%X", oct), Repeat: 1}
	if r.Fields == nil {
		r.Fields = []Field{}
	}
	if e.L1 != nil {
		r.Ch = e.L1.Channel.String()
		id, ps, hasPS := e.L1.IDs()
		r.CS = id.Hex()
		if hasPS {
			r.PS = ps.String()
		}
	}
	if e.Kind == decoder.EvDirect {
		r.Ch = "直接通話 " + r.Ch
	}
	dis := &Dissection{}
	dissectL1(dis, e.L1, &burstInfo{method: e.Method.String(), snr: e.Burst.SNR, cfo: e.Burst.CFO})
	var info []uint8
	if e.L1 != nil {
		info = e.L1.Info()
	}
	dissectLCCH(dis, r.Ch+" "+name, fields, notes, oct, info)
	r.Dis = dis
	if m := e.LCCH; m != nil {
		r.Paged = m.Paged
		if ri := m.Radio; ri != nil {
			r.Radio = fmt.Sprintf("n%d nSUB%d nPCH%d nGROUP%d nBS%d nP%d", ri.Interval, ri.NSub, ri.NPCH, ri.NGroup, ri.NBS, ri.NP)
			if len(ri.Carriers) > 0 {
				r.Radio += fmt.Sprintf(" 制御 %v", ri.Carriers)
			}
		}
		if a := m.Assign; a != nil {
			r.Assign = assignRec(a.Carrier, a.Slot, "リンクチャネル割当")
		}
	}
	key := r.Ch + "/" + r.Dir + "/" + r.CS + "/" + r.Hex + "/" + r.Text
	if s := c.seen[key]; s != nil && r.Assign == nil && wall-s.t < repeatSec {
		s.rec.Repeat++
		s.t = wall
		s.rec.TSec = wall
		c.sink.Emit(Event{Type: EvLCCH, Data: *s.rec})
		return
	}
	if len(c.seen) > 500 {
		for k, s := range c.seen {
			if wall-s.t >= repeatSec {
				delete(c.seen, k)
			}
		}
	}
	c.lcchNo++
	r.No = c.lcchNo
	c.seen[key] = &lcchSeen{t: wall, rec: &r}
	c.sink.Emit(Event{Type: EvLCCH, Data: r})
	if r.Assign != nil && e.Dir == l1.Down {
		c.std.follow(c, &followCtx{carrier: r.Assign.Carrier, slot: r.Assign.Slot, what: "リンクチャネル割当", fromMHz: c.cfg.MHz,
			wall: wall, cs: r.CS, ps: r.PS})
	}
}

func (c *Channel) onL3(e decoder.Event, wall float64) {
	m := e.L3
	via := "SACCH"
	fr := c.lastFrame[e.Slot]
	if fr != nil && fr.FACCH {
		via = "FACCH"
	}
	c.l3No++
	r := L3Rec{No: c.l3No, Idx: c.cfg.ID, MHz: c.cfg.MHz, Carrier: c.carrier, TSec: wall, Slot: e.Slot, Pair: e.Pair, Dir: dirText(e.Dir),
		Via: via, Proto: m.Proto, Type: int(m.Type), Name: m.Name, CallRef: -1, Text: m.Text(), Notes: m.Notes, Hex: fmt.Sprintf("%X", m.Raw),
		Called: m.Called, Calling: m.Calling, PSNumber: m.PSNumber, Release: m.Release, IEs: []IERec{}}
	if m.HasCall {
		r.CallRef = m.CallRef
	}
	dis := &Dissection{}
	dissectL1(dis, e.L1, &burstInfo{method: e.Method.String(), snr: e.Burst.SNR, cfo: e.Burst.CFO})
	if fr != nil {
		dissectL2(dis, fr, e.L1, e.Dir)
		r.L2 = fr.String()
	}
	dissectL3(dis, m)
	r.Dis = dis
	for _, ie := range m.IEs {
		ir := IERec{ID: ie.ID, Name: ie.Name, Hex: fmt.Sprintf("%X", ie.Raw), Fields: []Field{}}
		for _, f := range ie.Fields {
			ir.Fields = append(ir.Fields, Field{f.Name, f.Value})
		}
		r.IEs = append(r.IEs, ir)
	}
	if m.Key != nil {
		r.Key = fmt.Sprintf("%04X", *m.Key)
	}
	if m.Assign != nil {
		n := m.Assign.Carrier
		if n == 0 {
			n = c.carrier
		}
		what := m.Assign.What
		if what == "" {
			what = m.Name
		}
		r.Assign = assignRec(n, m.Assign.Slot, what)
	}
	cl := c.calls[e.Pair]
	if cl != nil {
		r.Call = cl.rec.No
		cl.rec.L3++
		setIf(&cl.rec.Called, m.Called)
		setIf(&cl.rec.Calling, m.Calling)
		setIf(&cl.rec.PSNumber, m.PSNumber)
		if m.Release {
			cl.rec.Release = true
		}
		cl.rec.LastMsg = m.Proto + " " + m.Name
		st := stateOf(m.Proto, m.Name, m.Release)
		if st != "" {
			cl.rec.State = st
		}
		if pu := purposeOf(m.Proto, st); pu != "" && cl.rec.Purpose != "通話" {
			cl.rec.Purpose = pu
		}
		if m.Key != nil {
			cl.key, cl.hasKey = *m.Key, true
			cl.rec.Key, cl.rec.KeyFrom = r.Key, "秘匿鍵設定"
		}
	}
	c.sink.Emit(Event{Type: EvL3, Data: r})
	if cl != nil {
		c.emitCall(cl)
	}
	if r.Assign != nil && e.Dir == l1.Down && r.Assign.Carrier != 0 {
		f := &followCtx{carrier: r.Assign.Carrier, slot: r.Assign.Slot, what: r.Assign.What, fromMHz: c.cfg.MHz, wall: wall}
		if cl != nil {
			f.cs, f.ps, f.psNum, f.called, f.calling = cl.rec.CS, cl.rec.PS, cl.rec.PSNumber, cl.rec.Called, cl.rec.Calling
			f.key, f.hasKey = cl.key, cl.hasKey
		}
		c.std.follow(c, f)
	}
}

func stateOf(proto, name string, release bool) string {
	switch {
	case release, strings.Contains(name, "解放"), strings.Contains(name, "切断"):
		return "解放"
	case proto == "MM" && strings.Contains(name, "位置登録"):
		return "位置登録"
	case proto != "CC":
		return ""
	case strings.Contains(name, "応答"):
		return "通話中"
	case strings.Contains(name, "呼出"):
		return "呼出"
	case strings.Contains(name, "呼設定"):
		return "呼設定"
	}
	return ""
}

func purposeOf(proto, state string) string {
	switch {
	case proto == "CC" && state != "" && state != "解放":
		return "通話"
	case state == "位置登録":
		return "位置登録"
	}
	return ""
}

func kindOf(r *CallRec) string {
	if r.Purpose == "位置登録" {
		return "位置登録"
	}
	return "通話"
}

func setIf(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}


func (c *Channel) confirm(pair int, in float64, sync bool) bool {
	if sync {
		c.pend[pair] = 0
		return true
	}
	if c.pend[pair] > 0 && in-c.pend[pair] <= confirmSec {
		c.pend[pair] = 0
		return true
	}
	c.pend[pair] = in
	return false
}

func (c *Channel) startCall(pair int, in, wall float64) *call {
	c.nextNo++
	cl := newCall()
	cl.startIn, cl.lastGood = in, in
	cl.rec = CallRec{No: c.nextNo, Idx: c.cfg.ID, MHz: c.cfg.MHz, Carrier: c.carrier, Pair: pair, TSec: wall, Open: true,
		State: "確立中", Route: "CS", Methods: map[string]int{}, Trend: []TrendPt{}}
	if c.directT > 0 && in-c.directT < directSec {
		cl.rec.Route = "直接"
	}
	c.calls[pair] = cl
	if f := c.std.claim(c.carrier, wall); f != nil {
		cl.rec.Follow = fmt.Sprintf("%.4f MHz の%s（%.1f 秒前・推定）から", f.fromMHz, f.what, wall-f.wall)
		setIf(&cl.rec.CS, f.cs)
		setIf(&cl.rec.PS, f.ps)
		setIf(&cl.rec.PSNumber, f.psNum)
		setIf(&cl.rec.Called, f.called)
		setIf(&cl.rec.Calling, f.calling)
		if f.hasKey {
			c.dec.SetKey(pair, f.key)
			cl.key, cl.hasKey = f.key, true
			cl.rec.Key, cl.rec.KeyFrom = fmt.Sprintf("%04X", f.key), "割当元から引き継ぎ"
		}
	}
	lag := math.Max(0, c.tIn()-in) + 0.05
	cl.rec.Base = c.sink.RecOpen(cl.rec.No, fmt.Sprintf("p%d", pair), lag)
	if cl.rec.Base != "" {
		cl.rec.Name = c.relName(cl.rec.Base)
		c.sink.RecNote(cl.rec.No, fmt.Sprintf("call_start %s キャリア %d（%.4f MHz）相対スロットの組 %d", c.wallAt(wall), c.carrier, c.cfg.MHz, pair))
		if cl.rec.Follow != "" {
			c.sink.RecNote(cl.rec.No, "follow "+cl.rec.Follow)
		}
		c.sink.Emit(Event{Type: EvRec, Rec: &Rec{Base: cl.rec.Base, Name: cl.rec.Name, Idx: c.cfg.ID, TSec: wall, Open: true, Reason: fmt.Sprintf("通話 #%d", cl.rec.No)}})
	}
	c.sink.MarkActive(3 * time.Second)
	c.mu.Lock()
	c.st.Calls++
	c.mu.Unlock()
	c.logf("call", "info", "通話 #%d の始まり（組 %d%s）", cl.rec.No, pair, map[bool]string{true: "・" + cl.rec.Follow, false: ""}[cl.rec.Follow != ""])
	c.emitCall(cl)
	return cl
}

func (c *Channel) endCall(pair int, reason string) {
	cl := c.calls[pair]
	if cl == nil {
		return
	}
	c.calls[pair] = nil
	c.dec.EndCall(pair)
	c.pushAudio(cl, cl.drain(true))
	end := c.sink.WallSec(cl.lastGood + slotSec)
	r := &cl.rec
	r.Open, r.EndTSec, r.Sec, r.EndReason = false, end, end-r.TSec, reason
	r.VoiceSec = float64(len(cl.pcm)) / audioRate
	if r.Base != "" {
		if len(cl.pcm) > 0 {
			if err := wavio.Write(rec.Path(r.Base, rec.Audio), cl.pcm, 1, audioRate); err != nil {
				c.logf("record", "error", "通話 #%d の音声を書けない: %v", r.No, err)
			} else {
				r.Audio = true
			}
		}
		for _, l := range c.callLines(r) {
			c.sink.RecNote(r.No, l)
		}
		tail := recTailSec
		if c.ddc == nil {
			tail = 0
		}
		c.sink.RecClose(r.No, tail)
		c.sink.Emit(Event{Type: EvRec, Rec: &Rec{Base: r.Base, Name: r.Name, Idx: c.cfg.ID, TSec: r.TSec, Reason: fmt.Sprintf("%s #%d（%s）", kindOf(r), r.No, reason),
			Sec: r.Sec, Audio: r.Audio}})
	}
	c.logf("call", "info", "%s #%d の終わり（%s・%.1f 秒・音声 %.1f 秒・下り %d/%d 上り %d/%d）", kindOf(r), r.No, reason, r.Sec, r.VoiceSec,
		r.DownOK, r.DownOK+r.DownBad, r.UpOK, r.UpOK+r.UpBad)
	c.emitCall(cl)
}

func (c *Channel) callLines(r *CallRec) []string {
	v := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	return []string{
		fmt.Sprintf("call_end %s（%.1f 秒・%s）", c.wallAt(r.EndTSec), r.Sec, r.EndReason),
		"purpose " + v(r.Purpose),
		"cs_id " + v(r.CS), "ps_id " + v(r.PS), "ps_number " + v(r.PSNumber), "called " + v(r.Called), "calling " + v(r.Calling),
		"key " + v(r.Key) + " " + r.KeyFrom,
		fmt.Sprintf("slots 下り %d/%d 上り %d/%d 同期バースト %d FACCH %d L3 %d", r.DownOK, r.DownOK+r.DownBad, r.UpOK, r.UpOK+r.UpBad, r.Sync, r.FACCH, r.L3),
		fmt.Sprintf("voice %.2f 秒（G.726 32 kbit/s・下りと上りを混ぜたもの）", r.VoiceSec),
	}
}

func (c *Channel) endAll(reason string) {
	for p := range c.calls {
		c.endCall(p, reason)
	}
}

func (c *Channel) pushAudio(cl *call, pcm []int16) {
	if len(pcm) == 0 {
		return
	}
	c.sink.Audio(cl.rec.No, pcm, audioRate)
}

func (c *Channel) emitCall(cl *call) {
	cl.lastEmit = c.tNow()
	r := cl.rec
	r.Methods = map[string]int{}
	for k, v := range cl.rec.Methods {
		r.Methods[k] = v
	}
	r.Trend = append([]TrendPt{}, cl.rec.Trend...)
	if r.Open {
		r.EndTSec = c.sink.WallSec(cl.lastGood)
		r.Sec = r.EndTSec - r.TSec
		r.VoiceSec = float64(len(cl.pcm)) / audioRate
	}
	c.sink.Emit(Event{Type: EvCall, Data: r})
}

func (c *Channel) after(force bool) {
	in := c.tIn()
	for p, cl := range c.calls {
		if cl == nil {
			continue
		}
		if in-cl.lastGood > callIdleSec {
			c.endCall(p, map[bool]string{true: "解放", false: "途絶"}[cl.rec.Release])
			continue
		}
		c.pushAudio(cl, cl.drain(false))
		if cl.rec.State == "確立中" && cl.rec.Purpose != "位置登録" && cl.rec.DownOK+cl.rec.UpOK > 100 {
			cl.rec.State = "通話中"
		}
		if now := c.tNow(); now-cl.lastEmit >= callEmitSec {
			c.emitCall(cl)
		}
	}
	c.publish(force)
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

func (c *Channel) logf(group, level, format string, a ...any) {
	text := fmt.Sprintf(format, a...)
	c.sink.Log("%.4f MHz: %s", c.cfg.MHz, text)
	l := LogLine{TSec: c.tNow(), Idx: c.cfg.ID, Group: group, Level: level, Text: text}
	c.sink.Emit(Event{Type: EvLog, Log: &l})
}

func (c *Channel) station() Station {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.st
	s.Methods = map[string]int{}
	for k, v := range c.st.Methods {
		s.Methods[k] = v
	}
	now := c.tNow()
	s.Watched = c.watched
	s.Synced = c.lastOK > 0 && now-c.lastOK <= syncedSec
	s.LevelDB = c.level
	s.LastTSec = c.lastOK
	s.PosTSec = now
	if c.avgN > 0 {
		s.CFOHz, s.SNRdB = c.cfoAvg/c.avgN, c.snrAvg/c.avgN
	}
	s.CS = []CSSeen{}
	for _, v := range c.cs {
		s.CS = append(s.CS, *v)
	}
	for i := 1; i < len(s.CS); i++ {
		for j := i; j > 0 && s.CS[j].N > s.CS[j-1].N; j-- {
			s.CS[j], s.CS[j-1] = s.CS[j-1], s.CS[j]
		}
	}
	s.Ext = map[string]any{"talking": s.Active > 0}
	if c.gate != nil {
		s.Ext["gate"] = map[string]int{"passed": c.gate.passed, "skipped": c.gate.skipped, "wide": c.gate.wide}
	}
	var note []string
	if c.carrier > 0 {
		note = append(note, fmt.Sprintf("#%d %s", c.carrier, s.Use))
	}
	if s.Control {
		note = append(note, "制御")
	}
	if len(s.CS) > 0 {
		note = append(note, "CS "+s.CS[0].CS)
	}
	if s.Active > 0 {
		note = append(note, fmt.Sprintf("通話 %d", s.Active))
	}
	s.Note = strings.Join(note, "・")
	return s
}

func (c *Channel) publish(force bool) {
	now := time.Now()
	if !force && now.Sub(c.lastPub) < stationTick {
		return
	}
	c.lastPub = now
	if len(c.slotBuf) > 0 {
		c.sink.Emit(Event{Type: EvSlots, Data: SlotBatch{Idx: c.cfg.ID, Items: c.slotBuf}})
		c.slotBuf = nil
	}
	c.mu.Lock()
	c.st.Active = 0
	for i := range c.st.Slots {
		c.st.Slots[i].Call, c.st.Slots[i].Privacy = 0, false
	}
	for p, cl := range c.calls {
		if cl == nil {
			continue
		}
		c.st.Active++
		for _, s := range []int{p, p + 4} {
			c.st.Slots[s].Call, c.st.Slots[s].Privacy = cl.rec.No, cl.hasKey
		}
	}
	c.mu.Unlock()
	st := c.station()
	c.sink.Emit(Event{Type: EvStation, Station: &st})
}

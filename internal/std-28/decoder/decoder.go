package decoder

import (
	"fmt"
	"math"

	"github.com/symysak/arib/internal/std-28/direct"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/l2"
	"github.com/symysak/arib/internal/std-28/l3"
	"github.com/symysak/arib/internal/std-28/lcch"
	"github.com/symysak/arib/internal/std-28/modem"
)

type Method int

const (
	MethodNone  Method = iota
	MethodCoh
	MethodDiff
	MethodChase
)

func (m Method) String() string {
	return [...]string{"CRC 外れ", "同期", "差動", "Chase"}[m]
}

type Kind int

const (
	EvSlot   Kind = iota
	EvLCCH
	EvL2
	EvL3
	EvVoice
	EvNote
	EvDirect
	EvKey
	EvKeyDrop
)

type Event struct {
	Kind   Kind
	T      float64
	Slot   int
	Pair   int
	Dir    l1.Dir
	Burst  *modem.Burst
	L1     *l1.Slot
	Method Method
	LCCH   *lcch.Message
	Direct *direct.Message
	Frame  *l2.Frame
	L3     *l3.Message
	PCM    []int16
	Text   string
	Key uint16
}

type VoiceDecoder interface {
	DecodeSlot(bits []uint8) []int16
	Reset()
}

type Config struct {
	ChaseSym int
	Keys []uint16
	NewVoice func() VoiceDecoder
	PlayBad bool
}

type Decoder struct {
	cfg    Config
	ref    float64
	hasRef bool
	slots  [8]*slotState
	cs     map[l1.CSID]int
	directInits []uint16
	keys        []uint16
	guess [4]keyGuesser
	manual    uint16
	hasManual bool
	lastSync [4]float64
	hasSync  [4]bool
}

const syncRunSec = 1.0

type slotState struct {
	kind     l1.Phys
	cfoSum   float64
	cfoN     float64
	init     uint16
	initOK   bool
	initHits int
	lastT    float64
	lastOK   float64
	sacch    l2.Assembler
	facch    l2.Assembler
	voice    VoiceDecoder
	key      uint16
	keyOn    bool
	keyCall bool
	lastPCM []int16
	pendInit uint16
	pendT    float64
	initChanged bool
	chkN, chkZero int
}

const initStaleSec = 0.5

const (
	keyCheckFrames = 50
	keyCheckZero   = 0.03
)

func New(cfg Config) *Decoder {
	if cfg.ChaseSym == 0 {
		cfg.ChaseSym = 8
	}
	if cfg.ChaseSym < 0 {
		cfg.ChaseSym = 0
	}
	d := &Decoder{cfg: cfg, cs: map[l1.CSID]int{}}
	d.keys = append(d.keys, cfg.Keys...)
	for i := range d.slots {
		d.slots[i] = &slotState{}
	}
	if newKeyGuesser != nil {
		for i := range d.guess {
			d.guess[i] = newKeyGuesser()
		}
	}
	return d
}

type keyGuesser interface {
	reset()
	add(bits []uint8) (key uint16, how string, ok bool)
}

var newKeyGuesser func() keyGuesser

const slotSec = l1.FrameSec / 8

func (d *Decoder) slotOf(b *modem.Burst) (int, float64) {
	ref := d.ref
	if !d.hasRef {
		ref = b.T
		if b.Dir == l1.Up {
			ref -= 4 * slotSec
		}
	}
	x := (b.T - ref) / slotSec
	k := int(math.Round(x))
	off := (x - float64(k)) * slotSec
	s := ((k % 8) + 8) % 8
	return s, off
}

func (d *Decoder) anchor(b *modem.Burst, off float64) {
	if !d.hasRef {
		d.ref = b.T
		if b.Dir == l1.Up {
			d.ref -= 4 * slotSec
		}
		d.hasRef = true
		return
	}
	if math.Abs(off) < 8.0/l1.SymbolRate {
		d.ref += off * 0.1
	}
}

func (d *Decoder) onGrid(b *modem.Burst, off float64) bool {
	if !d.hasRef {
		return true
	}
	lim := 8.0
	if b.Dir == l1.Up {
		lim = 16
	}
	return math.Abs(off) <= lim/l1.SymbolRate
}

func (d *Decoder) CFOHint(b *modem.Burst) modem.Hint {
	if !d.hasRef {
		return modem.Hint{}
	}
	x := (b.T - d.ref) / slotSec
	s := ((int(math.Round(x)) % 8) + 8) % 8
	st := d.slots[s]
	if st.cfoN < 4 {
		return modem.Hint{}
	}
	return modem.Hint{CFOValid: true, CFO: st.cfoSum / st.cfoN}
}

func (st *slotState) tracked(t, off float64) bool {
	return st.lastOK > 0 && t-st.lastOK < 1 && math.Abs(off) < 2.0/l1.SymbolRate
}

func (d *Decoder) Burst(b *modem.Burst) []Event {
	s, off := d.slotOf(b)
	st := d.slots[s]
	st.kind = b.Phys
	ev := Event{Kind: EvSlot, T: b.T, Slot: s, Pair: s % 4, Dir: b.Dir, Burst: b}
	slot, method := d.decodeL1(b, st, off)
	if method != MethodNone && !d.onGrid(b, off) && method != MethodCoh {
		method = MethodNone
	}
	ev.L1, ev.Method = slot, method
	out := []Event{ev}
	if method == MethodNone {
		st.sacch.Lost()
		if b.Phys == l1.PhysTraffic && d.cfg.PlayBad && slot != nil && slot.Channel == l1.ChTCH {
			out = append(out, d.voice(st, ev, slot, true)...)
		}
		return out
	}
	st.cfoSum = st.cfoSum*0.95 + b.CFO
	st.cfoN = st.cfoN*0.95 + 1
	st.lastOK = b.T
	d.anchor(b, off)
	if b.Dir == l1.Up {
		st.initChanged = false
	}
	if st.initChanged && b.Dir == l1.Down {
		st.initChanged = false
		e := ev
		e.Kind, e.Text = EvKeyDrop, fmt.Sprintf("スクランブルの初期値が %03X に替わった（CS が替わった）: この通話の鍵を捨てて当て直す", st.init)
		out = append(out, e)
		d.EndCall(ev.Pair)
	}
	if b.Phys == l1.PhysControl {
		out = append(out, d.control(st, ev, slot)...)
	} else {
		out = append(out, d.traffic(st, ev, slot)...)
	}
	return out
}

func (d *Decoder) decodeL1(b *modem.Burst, st *slotState, off float64) (*l1.Slot, Method) {
	inits := d.initsFor(b, st)
	try := func(bits []uint8) *l1.Slot {
		for _, in := range inits {
			if s := l1.Decode(bits, b.Phys, b.Dir, in); s.CRCOK && d.plausible(s, in, st) {
				return s
			}
		}
		return nil
	}
	if s := try(b.Coh); s != nil {
		d.learnInit(st, s)
		return s, MethodCoh
	}
	if s := try(b.Diff); s != nil {
		d.learnInit(st, s)
		return s, MethodDiff
	}
	stale := st.initOK && st.lastOK > 0 && b.T-st.lastOK > initStaleSec
	if (b.Phys == l1.PhysTraffic && (!st.initOK || stale) || b.Phys == l1.PhysControl) && b.Score >= 0.6 {
		for _, m := range []struct {
			bits []uint8
			how  Method
		}{{b.Coh, MethodCoh}, {b.Diff, MethodDiff}} {
			s := d.searchInit(b, m.bits)
			if s == nil {
				continue
			}
			if b.Phys == l1.PhysTraffic && !d.knownInit(s.Init) {
				if st.pendInit != s.Init || b.T-st.pendT > 1 {
					st.pendInit, st.pendT = s.Init, b.T
					break
				}
			}
			d.learnInit(st, s)
			return s, m.how
		}
	}
	if d.cfg.ChaseSym > 0 && st.tracked(b.T, off) && (b.Phys == l1.PhysControl || st.initOK) {
		var got *l1.Slot
		b.Chase(d.cfg.ChaseSym, func(bits []uint8) bool {
			for _, in := range inits {
				s := l1.Decode(bits, b.Phys, b.Dir, in)
				if s.CRCOK && d.plausible(s, in, st) && d.chaseOK(s, st) {
					got = s
					return true
				}
			}
			return false
		})
		if got != nil {
			return got, MethodChase
		}
	}
	in := uint16(l1.ControlInit)
	if b.Phys == l1.PhysTraffic {
		in = st.init
	}
	return l1.Decode(b.Coh, b.Phys, b.Dir, in), MethodNone
}

func (d *Decoder) initsFor(b *modem.Burst, st *slotState) []uint16 {
	var in []uint16
	if st.initOK {
		in = append(in, st.init)
	}
	if b.Phys == l1.PhysControl {
		in = append(in, l1.ControlInit)
	}
	for cs := range d.cs {
		v := l1.TrafficInit(cs)
		if !st.initOK || v != st.init {
			in = append(in, v)
		}
	}
	for _, v := range d.directInits {
		if !st.initOK || v != st.init {
			in = append(in, v)
		}
	}
	return in
}

func (d *Decoder) searchInit(b *modem.Burst, bits []uint8) *l1.Slot {
	for v := 0; v < 512; v++ {
		in := uint16(0x200 | v)
		s := l1.Decode(bits, b.Phys, b.Dir, in)
		if !s.CRCOK {
			continue
		}
		if b.Phys == l1.PhysControl {
			if s.Channel != l1.ChSync {
				continue
			}
			cs, _, _ := s.IDs()
			if l1.TrafficInit(cs) != in {
				continue
			}
		}
		if s.Channel == l1.ChUnknown {
			continue
		}
		return s
	}
	return nil
}

func (d *Decoder) plausible(s *l1.Slot, in uint16, st *slotState) bool {
	return s.Channel != l1.ChUnknown
}

func (d *Decoder) chaseOK(s *l1.Slot, st *slotState) bool {
	switch s.Channel {
	case l1.ChBCCH, l1.ChPCH, l1.ChSCCH, l1.ChSync:
		cs, _, _ := s.IDs()
		return d.cs[cs] > 0
	case l1.ChTCH, l1.ChFACCH, l1.ChTCH2:
		return true
	}
	return false
}

func (d *Decoder) learnInit(st *slotState, s *l1.Slot) {
	if s.Phys == l1.PhysTraffic || s.Channel == l1.ChSync {
		if s.Init == st.init {
			st.initHits++
		} else {
			if st.initOK && s.Phys == l1.PhysTraffic {
				st.initChanged = true
			}
			st.init, st.initHits = s.Init, 1
		}
		if st.initHits >= 1 {
			st.initOK = true
		}
	}
}

func (d *Decoder) control(st *slotState, ev Event, s *l1.Slot) []Event {
	cs, ps, hasPS := s.IDs()
	if s.Channel == l1.ChBCCH || s.Channel == l1.ChPCH || s.Channel == l1.ChSCCH || s.Channel == l1.ChSync {
		if s.Dir == l1.Down || s.Channel == l1.ChSCCH {
			d.cs[cs]++
		}
	}
	var out []Event
	switch s.Channel {
	case l1.ChSCCH:
		if direct.Is(s.Info()) {
			m := direct.Parse(s)
			if v := m.TrafficInit(); !containsInit(d.directInits, v) {
				d.directInits = append(d.directInits, v)
			}
			e := ev
			e.Kind, e.Direct, e.Text = EvDirect, m, m.Text()
			out = append(out, e)
			break
		}
		fallthrough
	case l1.ChBCCH, l1.ChPCH:
		m := lcch.Parse(s.Channel, s.Dir, s.Info())
		e := ev
		e.Kind, e.LCCH = EvLCCH, m
		e.Text = fmt.Sprintf("CS-ID %s", cs.Hex())
		if hasPS {
			e.Text += " PS-ID " + ps.String()
		}
		out = append(out, e)
	case l1.ChSync:
		d.syncSeen(ev.Pair, ev.T)
		e := ev
		e.Kind = EvNote
		e.Text = fmt.Sprintf("同期バースト CS-ID %s PS-ID %s", cs.Hex(), ps)
		out = append(out, e)
	}
	return out
}

func (d *Decoder) traffic(st *slotState, ev Event, s *l1.Slot) []Event {
	var out []Event
	if s.Channel != l1.ChUSPCH1 {
		if f := st.sacch.SACCH(s.SA()); f != nil {
			out = append(out, d.frame(st, ev, f, &st.sacch)...)
		}
	}
	switch s.Channel {
	case l1.ChFACCH:
		f := l2.ParseFACCH(s.I())
		out = append(out, d.frame(st, ev, f, &st.facch)...)
	case l1.ChTCH, l1.ChTCH2:
		out = append(out, d.voice(st, ev, s, false)...)
	}
	return out
}

func (d *Decoder) frame(st *slotState, ev Event, f *l2.Frame, a *l2.Assembler) []Event {
	e := ev
	e.Kind, e.Frame = EvL2, f
	out := []Event{e}
	msg, dup := a.Push(f)
	if dup || msg == nil {
		return out
	}
	m, err := l3.Parse(msg, ev.Dir)
	if err != nil {
		return out
	}
	e3 := ev
	e3.Kind, e3.L3 = EvL3, m
	out = append(out, e3)
	if m.Key != nil {
		d.setKey(ev.Pair, *m.Key, true)
	}
	return out
}

func (d *Decoder) setKey(pair int, key uint16, call bool) {
	for _, s := range []int{pair, pair + 4} {
		d.slots[s].key, d.slots[s].keyOn, d.slots[s].keyCall = key, true, call
		d.slots[s].chkN, d.slots[s].chkZero = 0, 0
	}
	d.keys = append(d.keys, key)
}

func (d *Decoder) SetKey(pair int, key uint16) {
	if pair < 0 {
		d.manual, d.hasManual = key, true
		for p := 0; p < 4; p++ {
			d.setKey(p, key, false)
		}
		return
	}
	d.setKey(pair, key, true)
}

func (d *Decoder) syncSeen(pair int, t float64) {
	if !d.hasSync[pair] || t-d.lastSync[pair] > syncRunSec {
		d.EndCall(pair)
	}
	d.lastSync[pair], d.hasSync[pair] = t, true
}

func (d *Decoder) EndCall(pair int) {
	if g := d.guess[pair]; g != nil {
		g.reset()
	}
	for _, x := range []int{pair, pair + 4} {
		st := d.slots[x]
		if !st.keyCall {
			continue
		}
		st.keyCall = false
		st.key, st.keyOn = d.manual, d.hasManual
		st.chkN, st.chkZero = 0, 0
	}
}

func (d *Decoder) voice(st *slotState, ev Event, s *l1.Slot, bad bool) []Event {
	bits := append([]uint8(nil), s.I()...)
	var out []Event
	if g := d.guess[ev.Pair]; g != nil && !st.keyOn && !bad {
		if k, how, ok := g.add(bits); ok && k != 0 {
			d.setKey(ev.Pair, k, true)
			e := ev
			e.Kind, e.Key, e.Text = EvKey, k, fmt.Sprintf("簡易秘話の鍵 %04X を%s当てた", k, how)
			out = append(out, e)
		}
	}
	if st.keyOn {
		l1.NewPrivacy(st.key).Apply(bits)
	}
	if st.keyOn && st.keyCall && !bad {
		if k, frac, wrong := st.keyCheck(bits); wrong {
			e := ev
			e.Kind, e.Key, e.Text = EvKeyDrop, k, fmt.Sprintf("簡易秘話の鍵 %04X が合わない（解いた符号語の %.0f%% が 0）: 捨てて当て直す", k, frac*100)
			out = append(out, e)
			d.EndCall(ev.Pair)
		}
	}
	if d.cfg.NewVoice == nil {
		return out
	}
	if st.voice == nil {
		st.voice = d.cfg.NewVoice()
	}
	pcm := st.voice.DecodeSlot(bits)
	st.lastPCM = pcm
	e := ev
	e.Kind, e.PCM = EvVoice, pcm
	if bad {
		e.Text = "CRC 外れ"
	}
	return append(out, e)
}

func (d *Decoder) CSIDs() []l1.CSID {
	var out []l1.CSID
	for c := range d.cs {
		out = append(out, c)
	}
	return out
}

func containsInit(a []uint16, v uint16) bool {
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}

func (d *Decoder) knownInit(v uint16) bool {
	for cs := range d.cs {
		if l1.TrafficInit(cs) == v {
			return true
		}
	}
	return containsInit(d.directInits, v)
}

func (d *Decoder) AddCSID(cs l1.CSID) {
	if d.cs[cs] == 0 {
		d.cs[cs] = 1
	}
}

func (st *slotState) keyCheck(bits []uint8) (k uint16, frac float64, wrong bool) {
	all0 := true
	for _, v := range bits {
		if v != 0 {
			all0 = false
			break
		}
	}
	if all0 {
		return 0, 0, false
	}
	for i := 0; i+4 <= len(bits); i += 4 {
		if bits[i]|bits[i+1]|bits[i+2]|bits[i+3] == 0 {
			st.chkZero++
		}
	}
	st.chkN++
	if st.chkN < keyCheckFrames {
		return 0, 0, false
	}
	frac = float64(st.chkZero) / float64(st.chkN*(len(bits)/4))
	st.chkN, st.chkZero = 0, 0
	return st.key, frac, frac > keyCheckZero
}

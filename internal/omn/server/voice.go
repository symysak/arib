package server


import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/symysak/arib/internal/omn"
	"github.com/symysak/arib/internal/omn/dsp"
	"github.com/symysak/arib/internal/rec"
	ambe2c "github.com/symysak/arib/internal/vocoder/ambe2-c"
	"github.com/symysak/arib/internal/voice"
	"github.com/symysak/arib/internal/wavio"
)

const (
	VoiceChannel voice.Channel = "omn-tch"
	callMinTCH = 3
	setupHoldSec = 15.0
	callTimeoutSec = 1.0
	recLagSec = 0.1
	recTailSec = 0.2
	codecName = "AMBE+ 4000/2400（前半が先。ambe2-c の RATET 26）"
)

func CodecStatus() string {
	if !ambe2c.Available() {
		return codecName + "・外部デコーダ ambe2-c が無いので鳴らさない（" + ambe2c.EnvDir + " か build/ambe2c）"
	}
	return codecName
}

type pairVoice struct{ *ambe2c.Pair4000 }

func (pairVoice) Name() string { return codecName }

func (p pairVoice) Transport(f voice.Frame) (voice.Unit, bool, error) {
	if len(f.Soft) != ambe2c.PairBits {
		return p.Pair4000.Transport(f)
	}
	u, chk, raw := p.SplitSoft(f.Bits, f.Soft)
	return voice.Unit{Data: u, Check: chk, Raw: raw}, true, nil
}

type audioBuf struct {
	mu  sync.Mutex
	pcm []int16
}

type callState struct {
	slot    int
	on      bool
	rec     CallRec
	base    string
	tr      *voice.Tracker
	audio   *audioBuf
	lastTCH float64
	pend  []voice.Frame
	notes []string
}

func (c *Channel) frameNo(s dsp.Slot, wall float64) int64 {
	raw := s.No / omn.Slots
	if a := c.dm.Acquisitions(); a != c.lastAcq {
		c.lastAcq = a
		if c.haveNo {
			step := max(int64(1), int64(math.Round((wall-c.lastNoT)/voice.FrameSec)))
			c.noBase = c.lastNo + step - raw
		}
	}
	no := raw + c.noBase
	if c.haveNo && no <= c.lastNo && wall > c.lastNoT {
		c.noBase += c.lastNo + 1 - no
		no = c.lastNo + 1
	}
	if !c.haveNo || no > c.lastNo {
		c.lastNo, c.lastNoT, c.haveNo = no, wall, true
	}
	return no
}

func (c *Channel) tch(n int, s dsp.Slot, wall float64, desc []float32, hard []uint8) {
	cs := &c.calls[n]
	f := voice.Frame{Ch: VoiceChannel, No: c.frameNo(s, wall), TimeSec: wall, Bits: omn.VoiceBits(hard), Soft: omn.VoiceSoft(desc)}
	if !cs.on {
		if len(cs.pend) > 0 && f.No != cs.pend[len(cs.pend)-1].No+1 {
			cs.pend = nil
		}
		cs.pend = append(cs.pend, f)
		su := c.setups[n]
		setup := su != nil && wall-su.last <= setupHoldSec
		if !setup && !ambe2c.PairOK(f.Bits, false) {
			cs.pend = nil
			return
		}
		if len(cs.pend) < callMinTCH && !setup {
			return
		}
		c.startCall(n, cs.pend[0].TimeSec)
		for _, p := range cs.pend {
			c.pushVoice(n, p)
		}
		cs.pend = nil
		return
	}
	c.pushVoice(n, f)
}

func (c *Channel) pushVoice(n int, f voice.Frame) {
	cs := &c.calls[n]
	cs.lastTCH = f.TimeSec
	cs.rec.Frames++
	if cs.tr != nil {
		cs.tr.Push(f, true)
	}
}

func (c *Channel) checkCalls(now float64) {
	for n := range c.calls {
		if cs := &c.calls[n]; cs.on && now-cs.lastTCH > callTimeoutSec {
			c.endCall(n, cs.lastTCH+voice.FrameSec, "TCH が途切れた")
		}
	}
}

func (c *Channel) startCall(n int, t0 float64) {
	cs := &c.calls[n]
	c.callNo++
	lag := recLagSec + math.Max(0, c.tNow()-t0)
	base := c.sink.RecOpen(n, fmt.Sprintf("st%d", n), lag)
	*cs = callState{slot: n, on: true, base: base, lastTCH: t0, pend: cs.pend}
	cs.rec = CallRec{No: c.callNo, Idx: c.cfg.ID, MHz: c.cfg.MHz, Slot: n, TSec: t0, Open: true, Base: base, Name: c.relName(base)}
	if su := c.setups[n]; su != nil && t0-su.last <= setupHoldSec {
		cs.rec.Setup, cs.rec.SetupTSec, cs.rec.SetupMsg = su.hex, su.tsec, su.msg
		c.markSetup(n, su)
		c.setups[n] = nil
	}
	cs.notes = append(cs.notes, fmt.Sprintf("%.4f MHz 録音開始（ST#%d）%s", c.cfg.MHz, n, c.wallAt(t0)))
	if cs.rec.Setup != "" {
		cs.notes = append(cs.notes, fmt.Sprintf("呼の設定 %.3f %s（%.2f 秒前）", cs.rec.SetupTSec, cs.rec.Setup, t0-cs.rec.SetupTSec))
	} else {
		cs.notes = append(cs.notes, "呼の設定 なし（受けていない）")
	}
	if c.std.cfg.NoVoice || !ambe2c.Available() {
		cs.rec.Codec = "鳴らさない（" + map[bool]string{true: "-no-voice", false: "外部デコーダ ambe2-c が無い"}[c.std.cfg.NoVoice] + "）"
	} else {
		cs.rec.Codec = codecName
		cs.tr = c.newTracker(n)
	}
	cs.notes = append(cs.notes, "符号器 "+cs.rec.Codec)
	if base != "" {
		c.sink.RecNote(n, fmt.Sprintf("omn %.4f MHz（オフセット %+.1f kHz）ST#%d 通話の開始 %.3f %s DDC %.0f Hz",
			c.cfg.MHz, c.cfg.OffHz/1e3, n, t0, c.wallAt(t0), c.dm.BasebandRate()))
		if cs.rec.Setup != "" {
			c.sink.RecNote(n, fmt.Sprintf("setup %.3f %s", cs.rec.SetupTSec, cs.rec.Setup))
		}
		r := Rec{Base: base, Name: cs.rec.Name, Idx: c.cfg.ID, TSec: t0, Open: true, Reason: fmt.Sprintf("ST#%d 車内放送", n)}
		c.sink.Emit(Event{Type: EvRec, Rec: &r})
	} else {
		c.logf("record", "warn", "ST#%d の通話を検知したが録音を開けなかった", n)
	}
	c.mu.Lock()
	c.st.Calls++
	c.st.Recording = true
	c.st.Talking, c.st.TalkSlot = true, n
	c.st.Slot[n].Busy = true
	c.mu.Unlock()
	rr := cs.rec
	c.sink.Emit(Event{Type: EvCall, Data: &rr})
	c.sink.MarkActive(2 * time.Second)
	setup := "呼の設定なし"
	if cs.rec.Setup != "" {
		setup = "呼の設定 " + cs.rec.Setup
	}
	c.logf("call", "info", "ST#%d 通話の開始（%s）", n, setup)
	c.publish(true)
}

func (c *Channel) markSetup(n int, su *setupInfo) {
	if r := c.runs[n]; r != nil && r.rec.No == su.msg {
		r.rec.Call = c.callNo
		c.emitRun(r, r.rec.LastTSec)
		return
	}
	m := MsgRec{No: su.msg, Idx: c.cfg.ID, MHz: c.cfg.MHz, TSec: su.tsec, LastTSec: su.last, Slot: n, Type: fmt.Sprintf("%02X", omn.TypeCallSet),
		Kind: "callset", Label: omn.TypeName(omn.TypeCallSet), Text: "呼の設定 " + su.hex, Hex: su.hex, Pos: -1, Call: c.callNo,
		Rep: max(1, int(math.Round((su.last-su.tsec)/voice.FrameSec))+1)}
	c.sink.Emit(Event{Type: EvMsg, Data: &m})
}

func (c *Channel) newTracker(n int) *voice.Tracker {
	cs := &c.calls[n]
	tr := voice.New()
	tr.Lossless = c.std.cfg.Lossless
	tr.MaxGap = math.MaxInt32
	tr.NewCodec = func() (voice.Voice, error) { return pairVoice{&ambe2c.Pair4000{OddFirst: false}}, nil }
	buf := &audioBuf{}
	cs.audio = buf
	id := c.cfg.ID
	audio := c.std.audio
	tr.Sink = func(pcm []int16) {
		buf.mu.Lock()
		buf.pcm = append(buf.pcm, pcm...)
		buf.mu.Unlock()
		if audio != nil {
			audio(id, pcm, voice.SampleRate)
		}
	}
	return tr
}

func (c *Channel) endCall(n int, end float64, why string) {
	cs := &c.calls[n]
	cs.pend = nil
	if !cs.on {
		return
	}
	r := &cs.rec
	r.Open, r.EndTSec, r.Reason = false, end, why
	r.Sec = math.Max(0, end-r.TSec)
	if cs.tr != nil {
		cs.tr.Finish()
		if err := cs.tr.Error(); err != nil {
			c.logf("call", "warn", "ST#%d の音声の復号器: %v", n, err)
			cs.notes = append(cs.notes, fmt.Sprintf("復号器の誤り %v", err))
		}
		st := cs.tr.Snapshot()
		r.Units, r.UnitsOK, r.Stats = st.Frames, st.CheckOK, st.Text()
		cs.notes = append(cs.notes, "voice_stats "+st.Text())
	}
	if cs.audio != nil && cs.base != "" {
		cs.audio.mu.Lock()
		pcm := cs.audio.pcm
		cs.audio.mu.Unlock()
		if len(pcm) > 0 {
			name := rec.Path(cs.base, rec.Audio)
			if err := wavio.Write(name, pcm, 1, voice.SampleRate); err != nil {
				c.logf("record", "warn", "音声 WAV を書けない: %v", err)
			} else {
				r.Audio, r.AudioSec = true, float64(len(pcm))/voice.SampleRate
				cs.notes = append(cs.notes, fmt.Sprintf("音声 %.1f 秒 → %s", r.AudioSec, name))
			}
		}
	}
	cs.notes = append(cs.notes, fmt.Sprintf("終了 %s（%.2f 秒・TCH %d フレーム）理由 %s", c.wallAt(end), r.Sec, r.Frames, why))
	if cs.base != "" {
		if err := os.WriteFile(rec.Path(cs.base, rec.Calls), []byte(strings.Join(cs.notes, "\n")+"\n"), 0o644); err != nil {
			c.logf("record", "warn", "通話ログを書けない: %v", err)
		}
		c.sink.RecNote(n, fmt.Sprintf("終了 %.3f %s 理由 %s TCH %d フレーム %.2f 秒 %s", end, c.wallAt(end), why, r.Frames, r.Sec, r.Stats))
		c.sink.RecClose(n, recTailSec)
		reason := fmt.Sprintf("ST#%d 車内放送 TCH %d フレーム", n, r.Frames)
		if r.Audio {
			reason += fmt.Sprintf("（音声 %.1f 秒）", r.AudioSec)
		}
		rr := Rec{Base: cs.base, Name: r.Name, Idx: c.cfg.ID, TSec: r.TSec, Reason: reason, Sec: r.Sec, Audio: r.Audio}
		c.sink.Emit(Event{Type: EvRec, Rec: &rr})
	}
	out := *r
	c.sink.Emit(Event{Type: EvCall, Data: &out})
	c.logf("call", "info", "ST#%d 通話の終わり（%s・%.1f 秒・TCH %d フレーム・%s）", n, why, r.Sec, r.Frames, r.Stats)
	*cs = callState{slot: n}
	c.mu.Lock()
	c.st.Slot[n].Busy = false
	c.st.Talking, c.st.TalkSlot, c.st.Recording = false, -1, false
	for k := range c.calls {
		if c.calls[k].on {
			c.st.Talking, c.st.TalkSlot, c.st.Recording = true, k, true
		}
	}
	c.mu.Unlock()
	c.publish(true)
}

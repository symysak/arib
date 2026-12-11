package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/symysak/arib/internal/cliflag"
	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/std-28/cli"
	"github.com/symysak/arib/internal/std-28/decoder"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/modem"
	"github.com/symysak/arib/internal/vocoder/g726"
	"github.com/symysak/arib/internal/wavio"
)

const bin = "std-28"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "-version") {
		fmt.Print(credit.Text(bin))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "live" {
		ctx, stop := interruptContext()
		code := cli.Live(ctx, bin+" live", os.Args[2:], os.Stderr)
		stop()
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(bin, flag.ContinueOnError)
	fs.SetOutput(stderr)
	sampleRate := fs.Float64("fs", 0, "サンプルレート [Hz]（WAV なら省略可。tcp:// では必須）")
	format := fs.String("fmt", "s16", "tcp:// の標本形式（s16 / cf32 / cu8）")
	offset := fs.Float64("offset", 0, "キャリアのオフセット [kHz]（入力の中心から。信号が +f kHz にあるなら +f）")
	carrier := fs.Int("carrier", 0, "キャリア番号（表 3.5。録音の名前の周波数と合わせてオフセットを決める。0 なら -offset）")
	startSec := fs.Float64("start", 0, "開始位置 [s]")
	durSec := fs.Float64("duration", 0, "処理長 [s]（0 = 最後まで）")
	quiet := fs.Bool("quiet", false, "スロット毎の行を出さず、メッセージだけ表示")
	all := fs.Bool("all", false, "同じ内容の連続スロットも畳まずに全行出す")
	chase := fs.Int("chase", 8, "Chase で動かすシンボル数の上限（2^n 通り。0 で使わない）")
	keys := fs.String("key", "", "秘匿鍵コード（16 進 4 桁、カンマ区切り。秘匿鍵設定の信号が見えれば自動で使う）")
	audio := fs.String("audio", "", "音声の WAV の名前の頭（<頭>_S<スロット>.wav を組・向きごとに書く）")
	mix := fs.String("mix", "", "全部のスロットの音声を時刻を揃えて混ぜた WAV（live の .audio.wav と同じ形。局の録音 = 1 通話の読み直し・文字起こし向け）")
	playBad := fs.Bool("play-bad", false, "CRC の外れた TCH も鳴らす（感度優先。外れたフレームはぶつぶつした雑音になるので既定は切る）")
	fs.Usage = func() {
		fmt.Fprint(stderr, `ARIB RCR STD-28（PHS）π/4 シフト QPSK 受信デコーダ

  std-28 <入力> [オプション]

オプション:
`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(cliflag.ReorderArgs(fs, argv)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	src, err := iqsrc.Open(fs.Arg(0), iqsrc.Options{SampleRate: *sampleRate, Format: *format})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer src.Close()
	rate := src.SampleRate()
	if sk, ok := src.(iqsrc.Skipper); ok && *startSec > 0 {
		if err := sk.Skip(int64(*startSec * rate)); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	offHz := *offset * 1000
	if *carrier != 0 {
		c := l1.CarrierHz(*carrier)
		center := cliflag.FreqFromName(fs.Arg(0)) * 1e6
		if c == 0 || center == 0 {
			fmt.Fprintln(stderr, "-carrier には録音の名前の中心周波数（…_<MHz>MHz）が要る")
			return 2
		}
		offHz = c - center
	}
	fmt.Fprintf(stderr, "入力: %s（キャリアのオフセット %+.1f kHz）\n", src.Describe(), offHz/1000)
	cfg := decoder.Config{ChaseSym: *chase, PlayBad: *playBad}
	if *chase == 0 {
		cfg.ChaseSym = -1
	}
	if *keys != "" {
		for _, k := range strings.Split(*keys, ",") {
			v, err := strconv.ParseUint(strings.TrimSpace(k), 16, 16)
			if err != nil {
				fmt.Fprintf(stderr, "-key %q: %v\n", k, err)
				return 2
			}
			cfg.Keys = append(cfg.Keys, uint16(v))
		}
	}
	if *audio != "" || *mix != "" {
		cfg.NewVoice = func() decoder.VoiceDecoder { return g726.NewDecoder(4) }
	}
	dec := decoder.New(cfg)
	for _, k := range cfg.Keys {
		dec.SetKey(-1, k)
	}
	dm := modem.New(rate, offHz)
	dm.CFOHint = dec.CFOHint

	pr := &printer{w: stdout, quiet: *quiet, all: *all}
	mixer := &voiceMix{frames: map[int]*[mixPCM]int32{}}
	pcm := map[int][]int16{}
	stats := map[decoder.Method]int{}
	handle := func(bs []*modem.Burst) {
		for _, b := range bs {
			b.T += *startSec
			for _, e := range dec.Burst(b) {
				if e.Kind == decoder.EvSlot {
					stats[e.Method]++
				}
				if e.Kind == decoder.EvVoice {
					if *audio != "" {
						pcm[e.Slot] = append(pcm[e.Slot], e.PCM...)
					}
					if *mix != "" {
						mixer.add(e.T, e.Slot, e.PCM)
					}
				}
				pr.event(e)
			}
		}
	}
	chunk := int(rate * 0.05)
	var total int64
	limit := int64(*durSec * rate)
	for {
		buf, err := src.Read(chunk)
		if len(buf) > 0 {
			total += int64(len(buf))
			handle(dm.Feed(buf))
		}
		if err != nil || (limit > 0 && total >= limit) {
			break
		}
	}
	handle(dm.Flush())
	pr.flushAll()
	fmt.Fprintf(stderr, "処理 %.1f 秒: CRC 通過 同期 %d・差動 %d・Chase %d、外れ %d。CS-ID %v\n", float64(total)/rate,
		stats[decoder.MethodCoh], stats[decoder.MethodDiff], stats[decoder.MethodChase], stats[decoder.MethodNone], dec.CSIDs())
	for s, p := range pcm {
		name := fmt.Sprintf("%s_S%d.wav", *audio, s)
		if err := wavio.Write(name, p, 1, 8000); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stderr, "音声 %s（%.1f 秒）\n", name, float64(len(p))/8000)
	}
	if *mix != "" {
		p, voiced := mixer.pcm()
		if err := wavio.Write(*mix, p, 1, 8000); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stderr, "音声 %s（%.1f 秒・声のある枠 %.1f 秒）\n", *mix, float64(len(p))/8000, voiced)
	}
	return 0
}

const mixPCM = 40

type voiceMix struct {
	frames map[int]*[mixPCM]int32
	lo, hi int
	has    bool
}

func (m *voiceMix) add(t float64, slot int, pcm []int16) {
	k := int(math.Round((t - float64(slot)*l1.FrameSec/8) / l1.FrameSec))
	f := m.frames[k]
	if f == nil {
		f = &[mixPCM]int32{}
		m.frames[k] = f
	}
	for i := 0; i < len(pcm) && i < mixPCM; i++ {
		f[i] += int32(pcm[i])
	}
	if !m.has || k < m.lo {
		m.lo = k
	}
	if !m.has || k > m.hi {
		m.hi = k
	}
	m.has = true
}

func (m *voiceMix) pcm() ([]int16, float64) {
	if !m.has {
		return nil, 0
	}
	out := make([]int16, 0, (m.hi-m.lo+1)*mixPCM)
	for k := m.lo; k <= m.hi; k++ {
		f := m.frames[k]
		for i := 0; i < mixPCM; i++ {
			var v int32
			if f != nil {
				v = max(-32768, min(32767, f[i]))
			}
			out = append(out, int16(v))
		}
	}
	return out, float64(len(m.frames)) * l1.FrameSec
}

type printer struct {
	w          io.Writer
	quiet, all bool
	last       [8]string
	rep        [8]int
	lastT      [8]float64
}

func (p *printer) flush(s int) {
	if p.rep[s] > 1 {
		fmt.Fprintf(p.w, "%10.4fs S%d   ×%d（%.4fs まで同じ）\n", p.lastT[s], s, p.rep[s]-1, p.lastT[s])
	}
	p.rep[s] = 0
}

func (p *printer) flushAll() {
	for s := range p.last {
		p.flush(s)
	}
}

func (p *printer) event(e decoder.Event) {
	switch e.Kind {
	case decoder.EvSlot:
		if p.quiet {
			return
		}
		ch := "?"
		if e.L1 != nil {
			ch = e.L1.Channel.String()
		}
		key := fmt.Sprintf("%s %s %s", e.Dir, ch, e.Method)
		if !p.all && key == p.last[e.Slot] {
			p.rep[e.Slot]++
			p.lastT[e.Slot] = e.T
			return
		}
		p.flush(e.Slot)
		p.last[e.Slot], p.rep[e.Slot], p.lastT[e.Slot] = key, 1, e.T
		fmt.Fprintf(p.w, "%10.4fs S%d %s  SN %4.1f dB  ずれ %+6.0f Hz\n", e.T, e.Slot, key, e.Burst.SNR, e.Burst.CFO)
	case decoder.EvLCCH:
		fmt.Fprintf(p.w, "%10.4fs S%d   %s  %s\n", e.T, e.Slot, e.LCCH.Text(), e.Text)
	case decoder.EvL2:
		if !p.quiet {
			fmt.Fprintf(p.w, "%10.4fs S%d   L2 %s %s\n", e.T, e.Slot, map[bool]string{true: "FACCH", false: "SACCH"}[e.Frame.FACCH], e.Frame)
		}
	case decoder.EvL3:
		fmt.Fprintf(p.w, "%10.4fs S%d   %s  %s\n", e.T, e.Slot, e.Dir, e.L3.Text())
	case decoder.EvDirect:
		fmt.Fprintf(p.w, "%10.4fs S%d   %s\n", e.T, e.Slot, e.Text)
	case decoder.EvNote, decoder.EvKey, decoder.EvKeyDrop:
		fmt.Fprintf(p.w, "%10.4fs S%d   %s\n", e.T, e.Slot, e.Text)
	}
}

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/symysak/arib/internal/cliflag"
	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/omn"
	"github.com/symysak/arib/internal/omn/cli"
	"github.com/symysak/arib/internal/omn/dsp"
	"github.com/symysak/arib/internal/vocoder/ambe"
	ambe2c "github.com/symysak/arib/internal/vocoder/ambe2-c"
)

const bin = "omn"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "live" {
		ctx, stop := interruptContext()
		code := cli.Live(ctx, bin+" live", os.Args[2:], os.Stderr)
		stop()
		os.Exit(code)
	}
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "-version") {
		fmt.Print(credit.Text(bin))
		return
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const (
	callMinTCH = 3
	setupHoldSec = 15.0
	callTimeoutSec = 1.0
)

type call struct {
	on        bool
	t0, last  float64
	run       int
	lastFrame int64
	frames    int
	setupT    float64
	setupLast float64
	setupHex  string
}

func run(argv []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(bin, flag.ContinueOnError)
	fs.SetOutput(stderr)
	sampleRate := fs.Float64("fs", 0, "サンプルレート [Hz]（WAV なら省略可。.cu8 では必須）")
	format := fs.String("fmt", "", "標本形式（cf32 / s16 / cu8。拡張子から分かれば省略可）")
	offset := fs.Float64("offset", 0, "局の周波数 [kHz]（録音の中心から。局が +f kHz にあるなら +f）")
	startSec := fs.Float64("start", 0, "開始位置 [s]")
	durSec := fs.Float64("duration", 0, "処理長 [s]（0 = 最後まで）")
	quiet := fs.Bool("quiet", false, "ポーリング・時刻・単位の頭の電文を出さず、呼の設定・知らない電文・通話・集計だけ出す")
	all := fs.Bool("all", false, "同じ電文の連続も畳まずに全行出す")
	fs.Usage = func() {
		fmt.Fprint(stderr, `omn 受信デコーダ

  omn [オプション] <録音>     FACCH の電文（待ち受けの 0x11 を除く）と通話の出入りを一覧
  omn live [オプション] -input <入力>[@<中心 MHz>][,gain=<dB>]…   ライブ Web モニタ（omn live -h）
  omn version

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
	fmt.Fprintf(stderr, "入力: %s\n", src.Describe())
	d := dsp.New(dsp.Config{SampleRate: rate, OffsetHz: *offset * 1000, StartSec: *startSec})

	var (
		slots, read, facch, crc, tchSlots, msgs, nCalls int
		vs                                              voiceStat
		calls                                           [omn.Slots]call
		last                                            [omn.Slots][omn.DataBytes]byte
		haveLast                                        [omn.Slots]bool
		rep                                             [omn.Slots]int
		lastT                                           [omn.Slots]float64
	)
	flush := func(n int) {
		if rep[n] > 1 {
			fmt.Fprintf(stdout, "%9.3fs ST#%d   ×%d（%.3fs まで同じ）\n", lastT[n], n, rep[n], lastT[n])
		}
		rep[n] = 0
	}
	endCall := func(n int, t float64, why string) {
		c := &calls[n]
		if !c.on {
			return
		}
		fmt.Fprintf(stdout, "%9.3fs ST#%d 通話の終わり（%s・%.2f 秒・TCH %d フレーム）\n", t, n, why, t-c.t0, c.frames)
		*c = call{}
	}
	chunk := int(rate * 0.1)
	var total int64
	limit := int64(*durSec * rate)
	for limit <= 0 || total < limit {
		iq, rerr := src.Read(chunk)
		total += int64(len(iq))
		for _, s := range d.Process(iq) {
			slots++
			n := int(s.No % omn.Slots)
			frame := s.No / omn.Slots
			for k := range calls {
				if c := &calls[k]; c.on && s.TimeSec-c.last > callTimeoutSec {
					endCall(k, c.last+0.04, "TCH が途切れた")
				}
			}
			if s.Soft == nil {
				continue
			}
			read++
			desc := omn.DescrambleSoft(s.Soft)
			c := &calls[n]
			kind := s.Tmpl.Kind
			f := omn.DecodeFACCH(desc)
			if kind == omn.KindTCH && f.OK {
				kind = omn.KindFACCH
			}
			switch kind {
			case omn.KindFACCH:
				facch++
				if !f.OK {
					continue
				}
				crc++
				if c.on {
					flush(n)
					endCall(n, s.TimeSec, "FACCH に戻った")
				}
				m := omn.ParseMessage(f.Data)
				if m.Type == omn.TypeCallSet {
					if c.setupT == 0 || s.TimeSec-c.setupLast > 1 {
						c.setupT = s.TimeSec
					}
					c.setupLast, c.setupHex = s.TimeSec, m.Hex()
				}
				if m.Type == omn.TypeIdle {
					flush(n)
					haveLast[n] = false
					continue
				}
				msgs++
				if *quiet && (m.Type == omn.TypePoll || m.Type == omn.TypeTime || m.Type == omn.TypeHead1 || m.Type == omn.TypeHead2) {
					continue
				}
				if !*all && haveLast[n] && last[n] == m.Raw {
					rep[n]++
					lastT[n] = s.TimeSec
					continue
				}
				flush(n)
				last[n], haveLast[n], rep[n], lastT[n] = m.Raw, true, 1, s.TimeSec
				text := m.Text()
				if !strings.Contains(text, m.Hex()) {
					text += " | " + m.Hex()
				}
				fmt.Fprintf(stdout, "%9.3fs ST#%d %s\n", s.TimeSec, n, text)
			case omn.KindTCH:
				tchSlots++
				if c.on {
					c.frames++
					c.last = s.TimeSec
					vs.add(desc)
					continue
				}
				setup := c.setupT > 0 && s.TimeSec-c.setupLast <= setupHoldSec
				if !setup && !ambe2c.PairOK(omn.VoiceBits(omn.Hard(desc)), false) {
					c.run = 0
					continue
				}
				if c.run > 0 && frame == c.lastFrame+1 {
					c.run++
				} else {
					c.run = 1
				}
				c.lastFrame = frame
				if c.run < callMinTCH && !setup {
					continue
				}
				flush(n)
				haveLast[n] = false
				nCalls++
				t0 := s.TimeSec - float64(c.run-1)*0.04
				how := "呼の設定なし"
				if setup {
					how = fmt.Sprintf("呼の設定 %.3fs〜%.3fs %s", c.setupT, c.setupLast, c.setupHex)
				}
				fmt.Fprintf(stdout, "%9.3fs ST#%d 通話の始まり（%s）\n", t0, n, how)
				*c = call{on: true, t0: t0, last: s.TimeSec, frames: c.run}
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				fmt.Fprintln(stderr, rerr)
			}
			break
		}
	}
	end := *startSec + float64(total)/rate
	for n := range calls {
		flush(n)
		endCall(n, calls[n].last+0.04, "録音の終わり")
	}
	pct := func(a, b int) float64 {
		if b == 0 {
			return 0
		}
		return 100 * float64(a) / float64(b)
	}
	if vs.frames > 0 {
		fmt.Fprintf(stderr, "通話の音声 20 ms %d 枚: 鳴る %d（%.1f%%。軟判定・距離 ≤%d）・硬判定なら %d（%.1f%%・≤%d）\n",
			vs.frames, vs.soft, pct(vs.soft, vs.frames), ambe2c.PairSoftMaxDist, vs.hard, pct(vs.hard, vs.frames), ambe2c.PairMaxDist)
	}
	fmt.Fprintf(stderr, "処理 %.1f 秒（%.1f〜%.1f 秒）: スロット %d（読めた %d）FACCH %d・CRC OK %d（%.3f%%）・TCH %d・電文 %d（待ち受けを除く）・通話 %d・捕捉 %d 回・周波数ずれ %+.0f Hz\n",
		float64(total)/rate, *startSec, end, slots, read, facch, crc, pct(crc, facch), tchSlots, msgs, nCalls, d.Acquisitions(), d.CFOHz())
	return 0
}

type voiceStat struct{ frames, soft, hard int }

func (v *voiceStat) add(desc []float32) {
	bits := omn.VoiceBits(omn.Hard(desc))
	sv := omn.VoiceSoft(desc)
	hf := ambe2c.PairFrames(bits, false)
	for k := 0; k < 2; k++ {
		v.frames++
		if _, d := ambe.Decode4000(hf[k]); d <= ambe2c.PairMaxDist {
			v.hard++
		}
		fs := make([]float32, ambe.Bits4000FEC)
		for i := range fs {
			fs[i] = sv[2*i+k]
		}
		if _, d := ambe.Decode4000Soft(fs); d <= ambe2c.PairSoftMaxDist {
			v.soft++
		}
	}
}

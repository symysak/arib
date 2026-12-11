package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/symysak/arib/internal/cliflag"
	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/rec"
	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/server"
)

const DefaultAddr = "127.0.0.1:8028"

const DefaultGainDB = 40.2

type Setup struct {
	Monitor *server.Monitor
	Addr    string
	LogDir  string
	Warn    string
}

var ErrUsage = errors.New("usage")

func ParseKeys(s string) ([]uint16, error) {
	var out []uint16
	for _, k := range strings.Split(s, ",") {
		k = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(k)), "0x")
		if k == "" {
			continue
		}
		v, err := strconv.ParseUint(k, 16, 16)
		if err != nil {
			return nil, fmt.Errorf("秘匿鍵 %q は 16 進 4 桁", k)
		}
		out = append(out, uint16(v))
	}
	return out, nil
}

const PrivateCenterMHz = 1899.8

const ControlCenterMHz = 1899.35

const FullBandRate = 13e6

func DefaultCenterMHz(src string, rate float64) float64 {
	if rate >= FullBandRate || (rate == 0 && (src == "pluto://usb" || strings.HasPrefix(src, "pluto://usb:"))) {
		return PrivateCenterMHz
	}
	return ControlCenterMHz
}

func PrivateCarriersMHz() []float64 {
	var out []float64
	for n := 251; n <= 255; n++ {
		out = append(out, l1.CarrierHz(n)/1e6)
	}
	for n := 1; n <= 37; n++ {
		out = append(out, l1.CarrierHz(n)/1e6)
	}
	return out
}

func Build(prog string, argv []string, stderr io.Writer) (*Setup, error) {
	fs := flag.NewFlagSet(prog, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var l cliflag.Live
	l.Register(fs, cliflag.LiveDefaults{System: server.System, Addr: DefaultAddr, GainDB: DefaultGainDB,
		Lock: "CRC の通ったバーストが 3 本",
		Preset: PrivateCarriersMHz(), PresetName: "自営用の全キャリア（表 3.5 の 251〜255・1〜37）",
		Centers: []float64{PrivateCenterMHz}, CentersName: "自営用の帯域の真ん中 1899.8 MHz"})
	pre := fs.Float64("pre", 1, "通話の I/Q 録音のプリロール [s]（通話と決まった瞬間より前を遡って残す）")
	noIQ := fs.Bool("no-iq", false, "通話の I/Q を書かない（サイドカーと音声だけ残す。I/Q は 384 kHz 2ch int16 = 1.5 MB/s）")
	keys := fs.String("key", "", "秘匿鍵コード（16 進 4 桁、カンマ区切り。全部の通話に掛ける。秘匿鍵設定の信号が見えればその通話には自動で掛ける）")
	chase := fs.Int("chase", 8, "Chase で動かすシンボル数の上限（2^n 通り。0 で使わない）")
	playBad := fs.Bool("play-bad", false, "CRC の外れた TCH も鳴らす（感度優先。外れたフレームはぶつぶつした雑音になるので既定は切る）")
	noFollow := fs.Bool("no-follow", false, "リンクチャネル割当・TCH 切替指示・TCH 追加割当が指すキャリアを監視に足さない")
	fs.Usage = func() {
		fmt.Fprintf(stderr, `ARIB RCR STD-28（第二世代コードレス電話 = PHS・自営用）ライブ Web モニタ

  %[1]s [オプション] -input <入力>[@<中心 MHz>][,gain=<dB>]…

<入力>:
  録音ファイル (.wav / .cf32 / .cu8)   実時間ペースで再生（-full-speed で全速。.cu8 は ,fs= が要る）
  sdrsharp://host:port                  同梱の SDR# プラグイン
  tcp://host:port                       生 I/Q（,fs= と ,fmt= が要る）
  rtltcp://host:port                    rtl_tcp（@<中心> に同調する。,gain= で利得）
  pluto://[host[:port]]                 ADALM-PLUTO（iiod のネットワーク。既定 192.168.2.1:30431。,fs= 既定 4 MS/s が天井付近）
  pluto://usb[:<serial>]                ADALM-PLUTO の USB 直結（-tags plutousb でビルド。,fs= 既定 16 ビット 7 MS/s・
                                        8 ビットのファーム（k-iseri/pluto-fw-isdbt の nano-8bit）なら 13.824 MS/s = 自営用の全帯域。,ppm= で基準のずれを正す）

1 局 = キャリア 1 本（300 kHz 間隔・π/4 シフト QPSK 192 ksym/s・5 ms のフレームに下り 4・上り 4 スロット）。
入力は局のまわり ±150 kHz が要る（1 局なら 384 kS/s 以上、帯域を見張るなら 2.4 MS/s など）。

既定では自営用の全キャリア 42 波（1893.5〜1906.1 MHz）のうち入力の帯域に入るものを全部見張る（-preset=false で止める）。
rtl_tcp・Pluto の中心を省けば、,fs= が 13 MS/s 以上なら帯域の真ん中 1899.8 MHz、それより狭ければ制御キャリア 2 本の
真ん中 1899.35 MHz に同調する（Pluto の既定 4 MS/s で 10〜20 番の 11 波）。1 台の Pluto で途切れずに取れるのは 4.5 MS/s
前後まで（USB の上限）なので、全帯域は -input を足して帯域を分ける。

例（周波数は架空）:
  %[1]s -input rtltcp://127.0.0.1:1234@<中心 MHz> -channels <キャリア1>,<キャリア2>
  %[1]s -scan -input rtltcp://127.0.0.1:1234@<中心 MHz>             表 3.5 の格子の上で帯域を見張って局を足す
  %[1]s -full-speed -input band.cf32@<中心 MHz>,fs=2400000 -channels <キャリア>

制御用キャリアの LCCH（報知・着呼・リンクチャネル割当）、通信用キャリアの SACCH・FACCH の L3（RT・MM・CC）、TCH の音声
（G.726 32 kbit/s。下りと上りを混ぜる）を読む。割当が指すキャリアは監視に足し（-no-follow で止める）、割当元の CS-ID・PS-ID・
発着番号・秘匿鍵を行き先の通話へ引き継ぐ（推定）。通話ごとに録音する: %[2]s（I/Q）・%[3]s（音声）・%[4]s（サイドカー）。
ブラウザで http://<addr>/ を開く。入力の終端で受信は止まり、画面は見られるまま残る。Ctrl-C で録音を閉じて終了する。

オプション:
`, prog, "<基名>."+string(rec.IQ), "<基名>."+string(rec.Audio), "<基名>."+string(rec.Text))
		fs.PrintDefaults()
	}
	if err := fs.Parse(cliflag.ReorderArgs(fs, argv)); err != nil {
		return nil, ErrUsage
	}
	if err := cliflag.CheckNoArgs(fs); err != nil {
		return nil, err
	}
	ks, err := ParseKeys(*keys)
	if err != nil {
		return nil, fmt.Errorf("-key: %v", err)
	}
	for i := range l.Inputs {
		in := &l.Inputs[i]
		if i == 0 && in.CenterMHz == 0 && iqsrc.Tunable(in.Source) {
			in.CenterMHz = DefaultCenterMHz(in.Source, in.SampleRate)
		}
	}
	plan, err := l.Plan()
	if err != nil {
		return nil, err
	}
	if l.LogDir == "" {
		return nil, fmt.Errorf("-log-dir は空にできない（受信のログと録音の置き場所）")
	}
	ec := l.Engine(plan)
	ec.LogOut, ec.PreS, ec.NoIQ = stderr, *pre, *noIQ
	cs := *chase
	if cs == 0 {
		cs = -1
	}
	m := server.NewMonitor(server.Config{Engine: ec, LedgerDir: l.LedgerDir(), Keys: ks, ChaseSym: cs, PlayBad: *playBad, NoFollow: *noFollow})
	return &Setup{Monitor: m, Addr: l.Addr, LogDir: l.LogDir, Warn: plan.Warn}, nil
}

func Live(ctx context.Context, prog string, argv []string, stderr io.Writer) int {
	s, err := Build(prog, argv, stderr)
	if err != nil {
		if !errors.Is(err, ErrUsage) {
			fmt.Fprintln(stderr, err)
		}
		return 2
	}
	if s.Warn != "" {
		fmt.Fprintln(stderr, s.Warn)
	}
	fmt.Fprintln(stderr, credit.Line())
	fmt.Fprintf(stderr, "STD-28（PHS）モニタ: http://%s/\n", s.Addr)
	fmt.Fprintf(stderr, "記録の保存先: %s/\n", rec.SystemDir(s.LogDir, server.System))
	if err := s.Monitor.ListenAndServe(ctx, s.Addr); err != nil {
		fmt.Fprintln(stderr, "終了:", err)
		return 1
	}
	return 0
}

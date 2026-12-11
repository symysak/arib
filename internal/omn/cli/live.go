package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/symysak/arib/internal/cliflag"
	"github.com/symysak/arib/internal/credit"
	"github.com/symysak/arib/internal/omn/server"
	"github.com/symysak/arib/internal/rec"
)

const DefaultAddr = "127.0.0.1:8160"

const DefaultGainDB = 49.6

type Setup struct {
	Monitor *server.Monitor
	Addr    string
	LogDir  string
	Warn    string
}

var ErrUsage = errors.New("usage")

func Build(prog string, argv []string, stderr io.Writer) (*Setup, error) {
	fs := flag.NewFlagSet(prog, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var l cliflag.Live
	l.Register(fs, cliflag.LiveDefaults{System: server.System, Addr: DefaultAddr, GainDB: DefaultGainDB,
		Lock: "FACCH の CRC が通るスロット"})
	pre := fs.Float64("pre", 1, "通話の I/Q 録音のプリロール [s]（通話と決まった瞬間より前を遡って残す）")
	noIQ := fs.Bool("no-iq", false, "通話の I/Q を書かない（サイドカー・calls.txt・音声だけ残す）")
	noTSV := fs.Bool("no-tsv", false, "電文の日ごとの TSV（<log-dir>/"+server.System+"/data/。待ち受けの 0x11 は書かない）を書かない")
	noVoice := fs.Bool("no-voice", false, "通話の音声を鳴らさない（通話の録音と記録は残す）")
	fs.Usage = func() {
		fmt.Fprintf(stderr, `omn ライブ Web モニタ

  %[1]s [オプション] -input <入力>[@<中心 MHz>][,gain=<dB>]…

<入力>:
  録音ファイル (.wav / .cf32 / .cu8)   実時間ペースで再生（-full-speed で全速。.cu8 は ,fs= が要る）
  sdrsharp://host:port                  同梱の SDR# プラグイン
  sdrpp://host:port                     同梱の SDR++ モジュール（sdrsharp:// と同じ形式）
  tcp://host:port                       生 I/Q（,fs= と ,fmt= が要る）
  rtltcp://host:port                    rtl_tcp（@<中心> に同調する。,gain= で利得）

例（周波数は架空）:
  %[1]s -input rtltcp://127.0.0.1:1234@<中心 MHz> -channels <局>
  %[1]s -scan -input rtltcp://127.0.0.1:1234@<中心 MHz>              帯域を見張って局を足す
  %[1]s -full-speed -input band.wav@<中心 MHz> -channels <局>

1 局 = 1 キャリア（25 kHz・DSTBC 16 ksym/s・40 ms のフレームに 4 スロット）。FACCH（同期ワードが反転）の電文を読み、
ポーリング要求（0x21）の編成番号 → 運用番号と旗・網の時刻（0x2F）・スーパーフレームの位置を画面に出す。
呼の設定（0x52）のあとスロットが TCH（同期ワードが反転なし）になったら通話（車内放送）とみて、スロットごとに録音する:
%[2]s（I/Q）・%[3]s（サイドカー）・%[4]s（通話の出入り）・%[5]s（AMBE+ 4000、ambe2-c があるとき）。
電文は <log-dir>/%[6]s/data/<日付>_<MHz>MHz.tsv にも書く（待ち受けを除く）。
ブラウザで http://<addr>/ を開く。入力の終端で受信は止まり、画面は見られるまま残る。Ctrl-C で録音を閉じて終了する。

オプション:
`, prog, "<基名>."+string(rec.IQ), "."+string(rec.Text), "."+string(rec.Calls), "."+string(rec.Audio), server.System)
		fs.PrintDefaults()
	}
	if err := fs.Parse(cliflag.ReorderArgs(fs, argv)); err != nil {
		return nil, ErrUsage
	}
	if err := cliflag.CheckNoArgs(fs); err != nil {
		return nil, err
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
	m := server.NewMonitor(server.Config{Engine: ec, LedgerDir: l.LedgerDir(), NoTSV: *noTSV, NoVoice: *noVoice})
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
	fmt.Fprintf(stderr, "omn モニタ: http://%s/\n", s.Addr)
	fmt.Fprintf(stderr, "音声: %s\n", server.CodecStatus())
	fmt.Fprintf(stderr, "記録の保存先: %s/\n", rec.SystemDir(s.LogDir, server.System))
	if err := s.Monitor.ListenAndServe(ctx, s.Addr); err != nil {
		fmt.Fprintln(stderr, "終了:", err)
		return 1
	}
	return 0
}

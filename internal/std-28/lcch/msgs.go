package lcch

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)

const (
	TypeIdle   = 0x00
	TypeAssign = 0x01
	TypeReject = 0x02
	TypeRequest = 0x01
	TypeRetry   = 0x02
	TypeRadio  = 0x09
	TypeSys    = 0x0A
	TypeSys2   = 0x0B
	TypeOption = 0x0F
)

const (
	BCCHBits = 62
	PCHBits  = 62
	SCCHBits = 34
)

func parse(m *Message, nbits int, ctx *Context) {
	want := 0
	switch m.Channel {
	case l1.ChBCCH, l1.ChPCH:
		want = BCCHBits
	case l1.ChSCCH:
		want = SCCHBits
	default:
		m.Name = "（リンクチャネル確立フェーズの標準形式でない: " + m.Channel.String() + "。未規定）"
		return
	}
	if nbits != want {
		m.note("I が %d ビット（%s は %d ビット）", nbits, m.Channel, want)
	}
	for len(m.Octets) < (want+7)/8 {
		m.Octets = append(m.Octets, 0)
	}
	if m.Channel == l1.ChPCH {
		m.Name = "着呼"
		parsePCH(m, ctx)
		return
	}
	if r := m.bits(1, 8, 8); r != 0 {
		m.note("オクテット 1 のビット 8（予約）が 1")
	}
	m.Type = byte(m.bits(1, 7, 1))
	if m.Type&0x40 != 0 {
		m.Name = "オプション用のメッセージ"
		m.add("メッセージ種別", "%07b", m.Type)
		if ctx.public() && m.Channel == l1.ChBCCH {
			m.note("公衆用の BCCH にオプション用のメッセージは無い（予約）")
		}
		m.add("中身", "%s", hexOctets(m.Octets[1:]))
		return
	}
	switch {
	case m.Channel == l1.ChSCCH && m.Dir == l1.Down:
		switch m.Type {
		case TypeIdle:
			m.Name = "アイドル"
			parseIdle(m)
			return
		case TypeAssign:
			m.Name = "リンクチャネル割当"
			parseAssign(m, ctx)
			return
		case TypeReject:
			m.Name = "リンクチャネル割当拒否"
			parseReject(m)
			return
		}
	case m.Channel == l1.ChSCCH:
		switch m.Type {
		case TypeRequest:
			m.Name = "リンクチャネル確立要求"
			parseRequest(m, ctx, false)
			return
		case TypeRetry:
			m.Name = "リンクチャネル確立再要求"
			parseRequest(m, ctx, true)
			return
		}
	case m.Channel == l1.ChBCCH:
		switch m.Type {
		case TypeRadio:
			m.Name = "無線チャネル情報報知"
			parseRadio(m, ctx)
			return
		case TypeSys:
			m.Name = "システム情報報知"
			parseSys(m, ctx)
			return
		case TypeSys2:
			m.Name = "第 2 システム情報報知"
			parseSys2(m, ctx)
			return
		case TypeOption:
			if ctx.public() {
				m.Name = "第 3 システム情報報知"
			} else {
				m.Name = "オプション情報報知"
			}
			parseOption(m, ctx)
			return
		}
	}
	m.Name = fmt.Sprintf("（予約のメッセージ種別 %07b）", m.Type)
	m.note("%s の%sでは予約のメッセージ種別 %07b（受信側では無視）", m.Channel, m.Dir, m.Type)
}

func (m *Message) bits(o, hi, lo int) int {
	if o < 1 || o > len(m.Octets) {
		return 0
	}
	v := int(m.Octets[o-1]) >> (lo - 1)
	return v & (1<<(hi-lo+1) - 1)
}

func bin(v, n int) string { return fmt.Sprintf("%0*b", n, v) }

func hexOctets(p []byte) string {
	var sb strings.Builder
	for i, b := range p {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", b)
	}
	return sb.String()
}

func carrierText(n int) string {
	if hz := l1.CarrierHz(n); hz != 0 {
		return fmt.Sprintf("%d（%.3f MHz）", n, hz/1e6)
	}
	return fmt.Sprintf("%d（予約）", n)
}

func (m *Message) absSlot(code int) {
	m.AbsSlot = code + 1
	m.add("絶対スロット番号", "第 %d スロット", code+1)
}

func lchTypeText(v int, public, assign, sys bool) string {
	switch v {
	case 0:
		return "標準（π/4 シフト QPSK 32kbit/s）"
	case 6, 7:
		if public {
			return "予約（" + bin(v, 3) + "）"
		}
		return "オプション（" + bin(v, 3) + "）"
	}
	if public && !sys {
		switch {
		case assign && v == 1:
			return "標準（π/4 シフト QPSK 16kbit/s）"
		case assign && v == 3:
			return "標準（π/2 シフト BPSK 16kbit/s）"
		case !assign && v == 3:
			return "標準（π/4 シフト QPSK 32kbit/s または 16kbit/s）"
		case !assign && v == 4:
			return "標準（π/4 シフト QPSK 32kbit/s または 16kbit/s または π/2 シフト BPSK 16kbit/s）"
		}
	}
	return "予約（" + bin(v, 3) + "）"
}

func lchProtoText(v int, public, sys bool) string {
	switch {
	case v == 0 && sys:
		return "標準（リンクチャネルのみ又はサービスチャネルの使用いずれも可能）"
	case v == 0:
		return "標準（サービスチャネルを使用する）"
	case v == 1 && !sys:
		return "標準（サービスチャネルを使用しない）"
	case v == 3 && !public:
		return "オプション（11）"
	}
	return "予約（" + bin(v, 2) + "）"
}

func versionText(v int) string {
	if v <= 4 {
		return fmt.Sprintf("バージョン %d（RCR STD-28／第 %d 版）", v+1, v+1)
	}
	return fmt.Sprintf("バージョン %d（予約）", v+1)
}

func versionsText(v int) string {
	var have []string
	for i := 0; i < 6; i++ {
		if v>>i&1 == 1 {
			s := fmt.Sprintf("%d", i+1)
			if i == 5 {
				s += "（予約）"
			}
			have = append(have, s)
		}
	}
	if len(have) == 0 {
		return "なし"
	}
	return "バージョン " + strings.Join(have, "・") + " 有"
}

func (m *Message) recvInstr(ctx *Context) {
	v := m.bits(8, 6, 1)
	ri := &RecvInstr{Pattern: -1}
	m.Instr = ri
	if v&1 == 0 {
		ri.Pattern = v >> 1 & 7
		ri.Bits56 = v >> 4 & 3
		m.add("報知受信指示", "グローバル定義情報パターン（%d）", ri.Pattern)
		if ctx.public() {
			use, eo := ri.Bits56&1, ri.Bits56>>1
			if use == 1 {
				m.add("偶奇識別使用指定ビット", "制御用キャリア構成が（1 0）である")
			} else {
				m.add("偶奇識別使用指定ビット", "制御用キャリア構成が（1 0）でない")
			}
			if use == 1 && ctx.radio().Related() {
				if eo == 1 {
					m.add("偶奇識別ビット", "奇数番の着信群を送信する LCCH")
				} else {
					m.add("偶奇識別ビット", "偶数番の着信群を送信する LCCH")
				}
			} else {
				m.add("偶奇識別ビット", "予約（%d）", eo)
			}
		} else if ri.Bits56 != 0 {
			m.add("報知受信指示のビット 6・5", "オプション（%s）", bin(ri.Bits56, 2))
		}
		return
	}
	ri.Local = true
	ri.Target = v >> 1 & 3
	ri.State = v >> 3 & 7
	var what string
	switch ri.Target {
	case 0:
		what = "システム情報報知受信指示"
	case 1:
		what = "第 2 システム情報報知受信指示"
	case 2:
		if ctx.public() {
			what = "予約（第 3 システム情報報知受信指示）"
		} else {
			what = "オプション情報報知受信指示"
		}
	default:
		what = "予約（11）"
	}
	m.add("報知受信指示", "ローカル情報報知受信指示: %s 状態番号 m=%d", what, ri.State)
}

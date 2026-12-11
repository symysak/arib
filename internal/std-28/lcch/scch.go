package lcch

import (
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
)


func parseIdle(m *Message) {
	if m.bits(2, 8, 1) != 0 || m.bits(3, 8, 1) != 0 || m.bits(4, 8, 1) != 0 || m.bits(5, 2, 1) != 0 {
		m.note("アイドルなのに情報要素が 0 でない（%s）", hexOctets(m.Octets[1:]))
	}
}

func (m *Message) extLCH(proto int, public, notify bool) (rt, mm, nt bool) {
	v := m.bits(2, 3, 1)
	switch proto {
	case 2:
		m.add("拡張 LCH プロトコル種別", "全域予約（%s）", bin(v, 3))
		return
	case 3:
		if public {
			m.add("拡張 LCH プロトコル種別", "全域予約（%s）", bin(v, 3))
		} else {
			m.add("拡張 LCH プロトコル種別", "全域オプション（%s）", bin(v, 3))
		}
		return
	}
	rt, mm = v>>1&1 == 1, v&1 == 1
	if notify {
		nt = v>>2&1 == 1
		m.add("通知情報受信指示", "%s", yesNo(nt, "有", "無"))
	} else if v>>2&1 == 1 {
		m.note("拡張 LCH プロトコル種別のビット 3 が 1（予約）")
	}
	m.add("RT 機能要求", "%s", yesNo(rt, "有", "無"))
	m.add("MM 機能要求", "%s", yesNo(mm, "有", "無"))
	return
}

func (m *Message) ccProto(proto int, public, sys bool) int {
	v := m.bits(3, 8, 7)
	switch proto {
	case 1, 2:
		m.add("CC プロトコル種別", "全域予約（%s）", bin(v, 2))
		return v
	case 3:
		if public {
			m.add("CC プロトコル種別", "全域予約（%s）", bin(v, 2))
		} else {
			m.add("CC プロトコル種別", "全域オプション（%s）", bin(v, 2))
		}
		return v
	}
	var s string
	switch {
	case v>>1 == 0 && sys:
		s = "ダイヤル信号一括送信必須"
	case v>>1 == 0:
		s = "ダイヤル信号一括送信"
	case sys:
		s = "ダイヤル信号分割送信可能"
	default:
		s = "ダイヤル信号分割送信"
	}
	if v>>1 == 1 && public {
		s += "（公衆用は予約）"
	}
	if v&1 == 1 {
		s += fmt.Sprintf("（ビット 7 が 1 = 予約。%s）", bin(v, 2))
	}
	m.add("CC プロトコル種別", "%s", s)
	return v
}

func parseRequest(m *Message, ctx *Context, retry bool) {
	pub := ctx.public()
	r := &LinkReq{Retry: retry}
	m.Request = r
	r.LCHType = m.bits(2, 8, 6)
	m.add("LCH 種別", "%s", lchTypeText(r.LCHType, pub, false, false))
	r.LCHProto = m.bits(2, 5, 4)
	m.add("LCH プロトコル種別", "%s", lchProtoText(r.LCHProto, pub, false))
	r.RT, r.MM, _ = m.extLCH(r.LCHProto, pub, false)
	r.CC = m.ccProto(r.LCHProto, pub, false)
	r.System = m.bits(3, 6, 4)
	m.add("システム種別", "%s", systemTypeText(r.System))
	v := m.bits(3, 3, 1)
	r.Version = v + 1
	m.add("RT・MM プロトコルバージョン", "%s", versionText(v))
	if retry {
		r.Reason = m.bits(4, 8, 4)
		m.add("理由表示", "%s", retryReasonText(r.Reason))
	} else {
		if x := m.bits(4, 8, 6); x != 0 {
			m.note("オクテット 4 のビット 8〜6（予約）が %s", bin(x, 3))
		}
		r.Band = m.bits(4, 5, 4)
		m.add("帯域通知", "%s", bandText(r.Band, pub))
	}
	r.AreaState = m.bits(4, 3, 1)
	if r.AreaState == 0 {
		m.add("エリア情報通知状態番号", "エリア情報保持なし")
	} else {
		m.add("エリア情報通知状態番号", "状態番号 %d", r.AreaState)
	}
	if o := m.bits(5, 2, 1); o != 0 {
		m.add("オプション（オクテット 5）", "%s", bin(o, 2))
	}
}

func systemTypeText(v int) string {
	switch v {
	case 0:
		return "公衆用システム（RCR STD-28／第 1 版に基づく自営用システムを含む）"
	case 1:
		return "RCR STD-28／第 2 版及び第 3 版に基づく自営用システム"
	}
	return fmt.Sprintf("システム種別 %d（予約）", v+1)
}

func bandText(v int, public bool) string {
	switch v {
	case 0:
		return "RCR STD-28／第 1 版／第 2 版／第 3 版に規定される周波数帯域に対応"
	case 1:
		if public {
			return "RCR STD-28／第 3 版 改訂-1 以降に規定される周波数帯域に対応"
		}
		return "3.2 版以降に規定される周波数帯域に対応"
	case 2:
		if public {
			return "RCR STD-28／第 4 版以降に規定される周波数帯域に対応"
		}
		return "予約（10）"
	}
	return "予約（11）"
}

func retryReasonText(v int) string {
	switch v {
	case 0x06:
		return "割当チャネル使用不可（受信品質劣化等により使用できない）"
	case 0x07:
		return "割当チャネル非対応 PS"
	case 0x08:
		return "割当キャリア非対応 PS"
	}
	if v >= 0x10 {
		return "オプション（" + bin(v, 5) + "）"
	}
	return "予約（" + bin(v, 5) + "）"
}

func parseAssign(m *Message, ctx *Context) {
	pub := ctx.public()
	a := &LinkAssign{}
	m.Assign = a
	a.LCHType = m.bits(2, 8, 6)
	m.add("LCH 種別", "%s", lchTypeText(a.LCHType, pub, true, false))
	if x := m.bits(2, 5, 4); x != 0 {
		m.note("オクテット 2 のビット 5〜4（予約）が %s", bin(x, 2))
	}
	a.RT, a.MM, a.Notify = m.extLCH(-1, pub, true)
	a.CC = m.ccProto(-1, pub, false)
	if x := m.bits(3, 6, 6); x != 0 {
		m.note("オクテット 3 のビット 6（予約）が 1")
	}
	a.RelSlot = m.bits(3, 5, 1) + 1
	m.add("相対スロット番号", "%d", a.RelSlot)
	a.Carrier = m.bits(4, 8, 1)
	m.add("キャリア番号", "%s", carrierText(a.Carrier))
	if l1.CarrierHz(a.Carrier) == 0 {
		m.note("キャリア番号 %d は予約", a.Carrier)
	}
	code := m.bits(5, 2, 1)
	m.absSlot(code)
	a.AbsSlot = code + 1
	a.Slot = (a.AbsSlot+a.RelSlot-2)%4 + 1
	m.add("通信用スロット", "第 %d スロット", a.Slot)
	if a.LCHType != 0 {
		m.note("TDMA スロット番号の式（§4.3.4.1.3 の注）は LCH 種別が標準（000）のときのもの")
	}
}

func parseReject(m *Message) {
	v := m.bits(2, 8, 1)
	m.Reject = v
	m.add("拒否理由", "%s", rejectText(v))
	if x := m.bits(3, 8, 1); x != 0 {
		m.note("オクテット 3（予約）が %02X", x)
	}
	if x := m.bits(4, 8, 1); x != 0 {
		m.add("オプション（オクテット 4）", "%02X", x)
	}
	if x := m.bits(5, 2, 1); x != 0 {
		m.add("オプション（オクテット 5）", "%s", bin(x, 2))
	}
}

func RejectText(v int) string { return rejectText(v) }

func rejectText(v int) string {
	switch v {
	case 0x01:
		return "CS 全スロット使用中"
	case 0x02:
		return "CS 空きチャネル無し"
	case 0x03:
		return "有線側空き出線無し"
	case 0x04:
		return "LCH 種別不一致"
	case 0x05:
		return "LCH プロトコル不一致"
	case 0x06:
		return "拡張 LCH プロトコル不一致"
	case 0x07:
		return "CC プロトコル不一致"
	case 0x09:
		return "輻輳規制中"
	case 0x0A:
		return "当該 CS 使用不可（ゾーン選択不可）"
	case 0x0B:
		return "RT・MM プロトコルバージョン不一致"
	}
	if v >= 0x80 {
		return fmt.Sprintf("オプション（%02X）", v)
	}
	return fmt.Sprintf("予約（%02X）", v)
}

func yesNo(b bool, y, n string) string {
	if b {
		return y
	}
	return n
}

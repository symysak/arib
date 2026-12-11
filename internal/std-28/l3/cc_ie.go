package l3

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)


func ccDecodeIE(m *Message, id int, c []byte, dir l1.Dir, bcSeen *bool) []Field {
	switch id {
	case ieBearer:
		f, voice := ccBearer(m, c)
		if !*bcSeen {
			*bcSeen = true
			m.Voice = voice
		}
		return f
	case ieCause:
		return ccCause(m, c)
	case ieCallState:
		f := []Field{{"呼状態", ccLook(ccCallStates, int(c[0]&0x3F))}}
		if cs := int(c[0] >> 6); cs != 0 {
			f = append(f, Field{"コーディング標準", ccLook(ccCodingStd, cs)})
		}
		return ccExtra(m, f, "呼状態", c, 1)
	case ieFacility:
		return ccFacility(m, c)
	case ieProgress:
		return ccProgress(m, c)
	case ieNotif:
		return ccExtra(m, []Field{{"通知", ccLook(ccNotifs, int(c[0]&0x7F))}}, "通知識別子", c, 1)
	case ieDisplay:
		return []Field{{"表示", ccIA5(c)}}
	case ieKeypad:
		s := ccKeypad(c)
		if m.Called == "" && ccDialString(c) {
			m.Called = string(c)
		}
		return []Field{{"キーパッド", s}}
	case ieSignal:
		return ccExtra(m, []Field{{"シグナル", ccLook(ccSignals, int(c[0]))}}, "シグナル", c, 1)
	case ieCalling:
		d, f := ccNumber(m, "発番号", c, true, false)
		if m.Calling == "" {
			m.Calling = d
		}
		return f
	case ieCalled:
		d, f := ccNumber(m, "着番号", c, false, false)
		m.Called = d
		return f
	case ieRedirect:
		_, f := ccNumber(m, "転送元番号", c, true, true)
		return f
	case ieCallingSub:
		return ccSubaddr(m, "発サブアドレス", c)
	case ieCalledSub:
		return ccSubaddr(m, "着サブアドレス", c)
	case ieLLC:
		return ccLLC(m, c)
	case ieHLC:
		return ccHLCDecode(m, c)
	case ieUserUser:
		return ccUserUser(c)
	case ieAOC:
		f := []Field{{"料金種別", ccAOCTypeName(int(c[0] & 0x0F))}}
		if c[0]&0x80 == 0 {
			m.note("CC: 料金通知のオクテット 3 の拡張ビットが 0")
		}
		if len(c) > 1 {
			f = append(f, Field{"料金", ccIA5(c[1:])})
		}
		return f
	case iePSID:
		s, f := ccPSNumber(m, c)
		if s != "" {
			m.PSNumber = s
		}
		return f
	case ieManual:
		return ccExtra(m, []Field{{"手動発信", ccLook(ccManual, int(c[0]&0x7F))}}, "手動発信識別子", c, 1)
	case ieCommType:
		return ccExtra(m, []Field{{"通信種別", ccLook(ccCommType, int(c[0]&0x7F))}}, "通信種別", c, 1)
	}
	_ = dir
	return []Field{{ccIEName(id), ccHex(c)}}
}

func ccExtra(m *Message, f []Field, name string, c []byte, n int) []Field {
	if len(c) > n {
		m.note("CC: %s が規定（%d オクテット）より長い", name, n+2)
		f = append(f, Field{name + "の続き（規定外）", ccHex(c[n:])})
	}
	return f
}

func ccHex(b []byte) string {
	var sb strings.Builder
	for i, x := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", x)
	}
	return sb.String()
}

func ccIA5(b []byte) string {
	var sb strings.Builder
	for _, x := range b {
		switch {
		case x >= 0x20 && x < 0x7F:
			sb.WriteByte(x)
		case x >= 0xA1 && x <= 0xDF:
			sb.WriteRune(rune(0xFF61 + int(x) - 0xA1))
		default:
			fmt.Fprintf(&sb, `\x%02X`, x)
		}
	}
	return sb.String()
}

func ccKeypad(b []byte) string {
	var sb strings.Builder
	for i := 0; i < len(b); i++ {
		if b[i] == 0x1B && i+1 < len(b) {
			switch b[i+1] {
			case 'H':
				sb.WriteString("〔フッキング〕")
				i++
				continue
			case 'P':
				sb.WriteString("〔ポーズ〕")
				i++
				continue
			}
		}
		sb.WriteString(ccIA5(b[i : i+1]))
	}
	return sb.String()
}

func ccDialString(b []byte) bool {
	for _, x := range b {
		if !(x >= '0' && x <= '9' || x == '*' || x == '#') {
			return false
		}
	}
	return len(b) > 0
}

func ccGroups(c []byte) (g [][]byte, open bool) {
	s := 0
	for i, x := range c {
		if x&0x80 != 0 {
			g = append(g, c[s:i+1])
			s = i + 1
		}
	}
	if s < len(c) {
		g = append(g, c[s:])
		open = true
	}
	return g, open
}

func ccBearer(m *Message, c []byte) ([]Field, *bool) {
	g, open := ccGroups(c)
	if open {
		m.note("CC: 伝達能力の最後のオクテットの拡張ビットが 0")
	}
	var f []Field
	var voice *bool
	o3 := g[0]
	itc := int(o3[0] & 0x1F)
	f = append(f, Field{"情報転送能力", ccLook(ccBCCap, itc)})
	if cs := int(o3[0]>>5) & 3; cs != 0 {
		f = append(f, Field{"コーディング標準", ccLook(ccCodingStd, cs)})
	}
	switch itc {
	case 0x00, 0x10:
		v := true
		voice = &v
	case 0x08:
		v := false
		voice = &v
	}
	if len(o3) > 1 {
		m.note("CC: 伝達能力のオクテット 3 が拡張されている（規定に無い）")
	}
	if len(g) < 2 {
		m.note("CC: 伝達能力にオクテット 4 が無い")
		return f, voice
	}
	o4 := g[1]
	f = append(f, Field{"転送モード", ccLook(map[int]string{0: "回線交換モード"}, int(o4[0]>>5)&3)})
	f = append(f, Field{"情報転送速度", ccLook(ccBCRate, int(o4[0]&0x1F))})
	if r := int(o4[0] & 0x1F); r != 0x0C && r != 0x10 {
		m.note("CC: 予約の情報転送速度（拒否の理由は着信で「端末属性不一致」・発信で「未提供伝達能力指定」）")
	}
	if len(o4) > 1 {
		m.note("CC: 伝達能力のオクテット 4 が拡張されている（規定に無い）")
	}
	f = append(f, ccLayerGroups(m, "伝達能力", g[2:], false)...)
	return f, voice
}

func ccLayerGroups(m *Message, ie string, g [][]byte, llc bool) []Field {
	var f []Field
	last := 0
	for _, grp := range g {
		layer := int(grp[0]>>5) & 3
		if layer == 0 {
			m.note("CC: %s のレイヤ識別が 00", ie)
			f = append(f, Field{ie + "の続き（規定外）", ccHex(grp)})
			continue
		}
		if layer <= last {
			m.note("CC: %s のレイヤ %d の順序が違う", ie, layer)
		}
		last = layer
		switch layer {
		case 1:
			f = append(f, ccL1(m, ie, grp, llc)...)
		case 2:
			if !llc {
				f = append(f, Field{"レイヤ 2", ccLook(nil, int(grp[0]&0x1F))})
				continue
			}
			f = append(f, ccL2(grp)...)
		case 3:
			if !llc {
				f = append(f, Field{"レイヤ 3", ccLook(nil, int(grp[0]&0x1F))})
				continue
			}
			f = append(f, ccL3(grp)...)
		}
	}
	return f
}

func ccL1(m *Message, ie string, g []byte, llc bool) []Field {
	proto := int(g[0] & 0x1F)
	tbl, rate, inter := ccBCL1, ccBCUserRate, ccBCInterRate
	if llc {
		tbl, rate, inter = ccLLCL1, ccLLCUserRate, ccLLCInterRate
	}
	f := []Field{{"レイヤ 1", ccLook(tbl, proto)}}
	if len(g) > 1 {
		o := g[1]
		f = append(f,
			Field{"同期／非同期", map[bool]string{false: "同期", true: "非同期"}[o&0x40 != 0]},
			Field{"インバンド交渉", map[bool]string{false: "不可", true: "可"}[o&0x20 != 0]},
			Field{"ユーザ速度", ccLook(rate, int(o&0x1F))})
	}
	if len(g) > 2 {
		o := g[2]
		if llc && proto == 0x08 {
			f = append(f,
				Field{"速度整合ヘッダ", map[bool]string{false: "含まない", true: "含む"}[o&0x40 != 0]},
				Field{"多重フレーム", map[bool]string{false: "サポートしない（UI のみ）", true: "サポート"}[o&0x20 != 0]},
				Field{"動作モード", map[bool]string{false: "ビットトランスペアレント", true: "プロトコルセンシティブ"}[o&0x10 != 0]},
				Field{"LLI 交渉", map[bool]string{false: "デフォルト LLI=256", true: "完全なプロトコル交渉"}[o&0x08 != 0]},
				Field{"割当／被割当", map[bool]string{false: "デフォルトは被割当", true: "割当のみ"}[o&0x04 != 0]},
				Field{"交渉", map[bool]string{false: "ユーザ情報メッセージ（一時的なシグナルコネクション）", true: "論理リンク 0 でインバンド"}[o&0x02 != 0]})
		} else {
			f = append(f,
				Field{"中間速度", ccLook(inter, int(o>>5)&3)},
				Field{"送信 NIC", map[bool]string{false: "網独立クロックで送信の必要無", true: "網独立クロックで送信の必要有"}[o&0x10 != 0]},
				Field{"受信 NIC", map[bool]string{false: "網独立クロックで受信不可", true: "網独立クロックで受信可"}[o&0x08 != 0]},
				Field{"送信フロー制御", map[bool]string{false: "不要", true: "必要"}[o&0x04 != 0]},
				Field{"受信フロー制御", map[bool]string{false: "不可", true: "可"}[o&0x02 != 0]})
		}
	}
	if len(g) > 3 {
		o := g[3]
		f = append(f,
			Field{"ストップビット数", ccLook(ccStopBits, int(o>>5)&3)},
			Field{"データビット数", ccLook(ccDataBits, int(o>>3)&3)},
			Field{"パリティ", ccLook(ccParity, int(o&7))})
	}
	if len(g) > 4 {
		o := g[4]
		f = append(f,
			Field{"二重モード", map[bool]string{false: "半二重", true: "全二重"}[o&0x40 != 0]},
			Field{"モデムタイプ", ccModemName(int(o&0x3F), llc)})
	}
	if len(g) > 5 {
		m.note("CC: %s のオクテット 5 が 5d より長い", ie)
		f = append(f, Field{ie + "の続き（規定外）", ccHex(g[5:])})
	}
	return f
}

func ccL2(g []byte) []Field {
	proto := int(g[0] & 0x1F)
	f := []Field{{"レイヤ 2", ccLook(ccLLCL2, proto)}}
	if len(g) > 1 {
		if proto == 0x10 {
			f = append(f, Field{"ユーザ特有レイヤ 2 情報", fmt.Sprintf("0x%02X", g[1]&0x7F)})
		} else {
			f = append(f, Field{"レイヤ 2 動作モード", ccLook(map[int]string{1: "通常モード", 2: "拡張モード"}, int(g[1]>>5)&3)})
			if q := int(g[1] & 3); q != 0 {
				f = append(f, Field{"JT-Q933 使用", ccLook(nil, q)})
			}
		}
	}
	if len(g) > 2 {
		f = append(f, Field{"ウインドウサイズ k", fmt.Sprint(int(g[2] & 0x7F))})
	}
	return f
}

func ccL3(g []byte) []Field {
	proto := int(g[0] & 0x1F)
	f := []Field{{"レイヤ 3", ccLook(ccLLCL3, proto)}}
	switch {
	case proto == 0x10 && len(g) > 1:
		f = append(f, Field{"ユーザ特有レイヤ 3 情報", fmt.Sprintf("0x%02X", g[1]&0x7F)})
	case proto == 0x0B && len(g) > 2:
		v := int(g[1]&0x0F)<<4 | int(g[2]&0x0F)
		f = append(f, Field{"追加レイヤ 3 プロトコル", ccLook(map[int]string{0xCC: "IP（RFC791）", 0xCF: "PPP（RFC1548）"}, v)})
	case proto >= 0x06 && proto <= 0x08:
		if len(g) > 1 {
			f = append(f, Field{"パケットシーケンス番号", ccLook(map[int]string{1: "通常", 2: "拡張"}, int(g[1]>>5)&3)})
		}
		if len(g) > 2 {
			f = append(f, Field{"デフォルトパケットサイズ", ccLook(ccPacketSize, int(g[2]&0x0F))})
		}
		if len(g) > 3 {
			f = append(f, Field{"パケットウインドウサイズ", fmt.Sprint(int(g[3] & 0x7F))})
		}
	}
	return f
}

func ccLLC(m *Message, c []byte) []Field {
	g, open := ccGroups(c)
	if open {
		m.note("CC: 低位レイヤ整合性の最後のオクテットの拡張ビットが 0")
	}
	o3 := g[0]
	f := []Field{{"LLC 情報転送能力", ccLook(ccLLCCap, int(o3[0]&0x1F))}}
	if cs := int(o3[0]>>5) & 3; cs != 0 {
		f = append(f, Field{"コーディング標準", ccLook(ccCodingStdLHC, cs)})
		if len(c) > 1 {
			f = append(f, Field{"LLC の続き（RCR 標準以外）", ccHex(c[1:])})
		}
		return f
	}
	if len(o3) > 1 {
		f = append(f, Field{"アウトバンド交渉", map[bool]string{false: "不可能", true: "可能"}[o3[1]&0x40 != 0]})
	}
	if len(g) < 2 {
		return f
	}
	o4 := g[1]
	f = append(f,
		Field{"LLC 転送モード", ccLook(map[int]string{0: "回線交換モード", 2: "予約（パケット交換モード）"}, int(o4[0]>>5)&3)},
		Field{"LLC 情報転送速度", ccLook(ccLLCRate, int(o4[0]&0x1F))})
	if len(o4) > 1 {
		f = append(f, Field{"レートマルチプライヤ", fmt.Sprint(int(o4[1] & 0x7F))})
	}
	return append(f, ccLayerGroups(m, "低位レイヤ整合性", g[2:], true)...)
}

func ccHLCDecode(m *Message, c []byte) []Field {
	cs := int(c[0]>>5) & 3
	f := []Field{}
	if cs != 0 {
		f = append(f, Field{"コーディング標準", ccLook(ccCodingStdLHC, cs)})
	}
	f = append(f,
		Field{"解釈法", ccLook(ccHLCInterp, int(c[0]>>2)&7)},
		Field{"プロトコルプロファイル表現法", ccLook(ccHLCPres, int(c[0]&3))})
	if c[0]&0x80 == 0 {
		m.note("CC: 高位レイヤ整合性のオクテット 3 の拡張ビットが 0")
	}
	if len(c) < 2 {
		return f
	}
	v := int(c[1] & 0x7F)
	switch cs {
	case 0:
		f = append(f, Field{"高位レイヤ特性", ccHLCName(v, false)})
	case 2:
		f = append(f, Field{"高位レイヤ特性（国内標準）", ccLook(ccHLCNational, v)})
	default:
		f = append(f, Field{"高位レイヤ特性", fmt.Sprintf("0x%02X", v)})
	}
	if len(c) > 2 {
		w := int(c[2] & 0x7F)
		switch {
		case cs == 0 && v >= 0x60 && v <= 0x6F:
			f = append(f, Field{"拡張オーディオビジュアル特性", ccLook(ccHLCAV, w)})
		case cs == 0:
			f = append(f, Field{"拡張高位レイヤ特性", ccHLCName(w, true)})
		default:
			f = append(f, Field{"拡張高位レイヤ特性", fmt.Sprintf("0x%02X", w)})
		}
	}
	return ccExtra(m, f, "高位レイヤ整合性", c, 3)
}

func ccCause(m *Message, c []byte) []Field {
	var f []Field
	i := 0
	o3 := c[0]
	f = append(f, Field{"生成源", ccLook(ccLocation, int(o3&0x0F))})
	if cs := int(o3>>5) & 3; cs != 0 {
		f = append(f, Field{"コーディング標準", ccLook(ccCodingStd, cs)})
	}
	i++
	if o3&0x80 == 0 {
		if i >= len(c) {
			m.note("CC: 理由表示のオクテット 3a が無い")
			return f
		}
		if r := int(c[i] & 0x7F); r != 0x05 {
			f = append(f, Field{"仕様種別", ccLook(ccCauseRec, r)})
		}
		i++
	}
	if i >= len(c) {
		m.note("CC: 理由表示値が無い")
		return f
	}
	v := int(c[i] & 0x7F)
	f = append(f, Field{"理由", fmt.Sprintf("%s（%d）", ccLook(ccCauses, v), v)},
		Field{"クラス", ccCauseClass[v>>4]})
	if c[i]&0x80 == 0 {
		m.note("CC: 理由表示値の拡張ビットが 0")
	}
	i++
	if i < len(c) {
		f = append(f, Field{"理由表示の続き（規定外。Q.931 の診断）", ccHex(c[i:])})
	}
	return f
}

func ccProgress(m *Message, c []byte) []Field {
	f := []Field{{"経過の生成源", ccLook(ccProgLocation, int(c[0]&0x0F))}}
	if cs := int(c[0]>>5) & 3; cs != 0 {
		f = append(f, Field{"コーディング標準", ccLook(ccCodingStd, cs)})
	}
	if len(c) < 2 {
		m.note("CC: 経過識別子の経過内容が無い")
		return f
	}
	f = append(f, Field{"経過", ccLook(ccProgDesc, int(c[1]&0x7F))})
	return ccExtra(m, f, "経過識別子", c, 2)
}

func ccNumber(m *Message, name string, c []byte, pres, reason bool) (string, []Field) {
	o3 := c[0]
	f := []Field{}
	i := 1
	ext := o3&0x80 != 0
	var fa []Field
	if !ext && pres && i < len(c) {
		a := c[i]
		fa = append(fa, Field{name + "表示", ccLook(ccPresent, int(a>>5)&3)},
			Field{name + "検証", ccLook(ccScreen, int(a&3))})
		i++
		ext = a&0x80 != 0
		if !ext && reason && i < len(c) {
			fa = append(fa, Field{"転送理由", ccLook(ccRedirReason, int(c[i]&0x0F))})
			ext = c[i]&0x80 != 0
			i++
		}
	}
	for !ext && i < len(c) {
		m.note("CC: %s のオクテット 3 の拡張が規定より長い", name)
		ext = c[i]&0x80 != 0
		i++
	}
	digits := c[i:]
	for _, d := range digits {
		if d&0x80 != 0 {
			m.note("CC: %s の番号ディジットのビット 8 が 1", name)
			break
		}
	}
	s := ccIA5(digits)
	f = append(f, Field{name, s},
		Field{name + "種別", ccLook(ccNumType, int(o3>>4)&7)},
		Field{name + "計画", ccLook(ccNumPlan, int(o3&0x0F))})
	return s, append(f, fa...)
}

func ccSubaddr(m *Message, name string, c []byte) []Field {
	t := int(c[0]>>4) & 7
	f := []Field{{name + "種別", ccLook(ccSubType, t)}}
	if c[0]&0x80 == 0 {
		m.note("CC: %s のオクテット 3 の拡張ビットが 0", name)
	}
	if t == 2 {
		f = append(f, Field{"アドレス信号の数", map[bool]string{false: "偶数", true: "奇数"}[c[0]&0x08 != 0]})
	}
	if len(c) > 1 {
		info := c[1:]
		f = append(f, Field{name, ccHex(info)})
		if t == 0 && info[0] == 0x50 && len(info) > 1 {
			f = append(f, Field{name + "（IA5）", ccIA5(info[1:])})
		}
		if len(info) > 20 {
			m.note("CC: %s のサブアドレス情報が 20 オクテットを超える", name)
		}
	}
	return f
}

func ccUserUser(c []byte) []Field {
	f := []Field{{"UU プロトコル識別子", ccUUProto(int(c[0]))}}
	if len(c) > 1 {
		if c[0] == 0x04 {
			f = append(f, Field{"ユーザ情報", ccIA5(c[1:])})
		} else {
			f = append(f, Field{"ユーザ情報", ccHex(c[1:])})
		}
	}
	return f
}

func ccAOCTypeName(v int) string {
	if v&0x08 != 0 {
		return fmt.Sprintf("オプション（0x%X）", v)
	}
	return ccLook(ccAOCType, v)
}

func ccPSNumber(m *Message, c []byte) (string, []Field) {
	svc := int(c[0]>>4) & 7
	f := []Field{{"呼出サービス種別", ccLook(ccCallSvc, svc)}}
	nib := []int{int(c[0] & 0x0F)}
	for _, x := range c[1:] {
		nib = append(nib, int(x>>4), int(x&0x0F))
	}
	bcd := func(n []int, max int) string {
		var sb strings.Builder
		for i, d := range n {
			if i >= max || d == 0 {
				break
			}
			switch {
			case d == 10:
				sb.WriteByte('0')
			case d <= 9:
				sb.WriteByte(byte('0' + d))
			default:
				fmt.Fprintf(&sb, "[%X]", d)
			}
		}
		return sb.String()
	}
	hex := func(n []int, k int) string {
		if len(n) < k {
			m.note("CC: PS 番号が 16 進 %d 桁に足りない", k)
			k = len(n)
		}
		var sb strings.Builder
		for _, d := range n[:k] {
			fmt.Fprintf(&sb, "%X", d)
		}
		return sb.String()
	}
	var s string
	switch svc {
	case 1, 4:
		s = bcd(nib, 13)
	case 2:
		s = hex(nib, 7)
	case 3:
		s = hex(nib, 13)
	case 5:
		if len(c) < 7 {
			m.note("CC: 拡張呼出サービス種別のオクテット 9 が無い")
			s = bcd(nib, 12)
			break
		}
		e := int(c[6] & 0x0F)
		f = append(f, Field{"拡張呼出サービス種別", ccLook(ccExtCallSvc, e)})
		s = bcd(nib, 12)
	default:
		f = append(f, Field{"PS 番号（生）", ccHex(c)})
		return "", f
	}
	if c[0]&0x80 != 0 {
		m.note("CC: PS 番号のオクテット 3 の予約ビットが 1")
	}
	f = append(f, Field{"PS 番号", s})
	return s, f
}

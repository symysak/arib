package l3

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)


func rtF(name, format string, a ...any) Field { return Field{name, fmt.Sprintf(format, a...)} }

func rtHex(b []byte) string {
	var sb strings.Builder
	for _, x := range b {
		fmt.Fprintf(&sb, "%02X", x)
	}
	return sb.String()
}

func rtOnOff(b bool, on, off string) string {
	if b {
		return on
	}
	return off
}

func rtDecodeIE(m *Message, t byte, id int, b []byte) []Field {
	switch id {
	case rtIEDefReq:
		f := []Field{
			rtF("エリア情報要求", "%s", rtOnOff(b[0]&1 != 0, "有", "無")),
			rtF("BPSK エリア情報要求", "%s", rtOnOff(b[0]&2 != 0, "有", "無")),
		}
		if b[0]&0x0C != 0 {
			f = append(f, rtF("定義情報種別の予約ビット", "0x%X", b[0]&0x0C))
		}
		return f
	case rtIEEncCtl:
		return []Field{rtF("秘話制御", "%s", rtOnOff(b[0]&1 != 0, "秘話機能を動作する", "秘話機能を停止する"))}
	case rtIEVOXCtl:
		return []Field{rtF("VOX 制御", "%s", rtOnOff(b[0]&1 != 0, "VOX 機能の禁止を解除する", "VOX 機能を禁止する"))}
	case rtIEZoneFunc:
		return []Field{rtF("ゾーン情報通知機能", "%s", rtOnOff(b[0]&1 != 0, "有", "無"))}
	case rtIEPSIDNotify:
		return []Field{rtF("通信中 PS-ID 交換", "%s", rtOnOff(b[0]&1 != 0, "有", "無"))}
	case rtIEArea:
		return rtArea(b)
	case rtIEBroadcast:
		return rtBroadcast(m, b)
	case rtIECarrier:
		return []Field{rtF("キャリア番号", "%s", rtCarrier(int(b[0])))}
	case rtIECause:
		return rtCause(b[0])
	case rtIECondFunc:
		return []Field{rtF("無線状態報告機能", "%s", rtOnOff(b[0]&1 != 0, "無線状態報告有／無線状態問合有", "無線状態報告無／無線状態問合無"))}
	case rtIECSID:
		c := rtCSID(b)
		return []Field{rtF("CS-ID", "%s（%s）", c.Hex(), c)}
	case rtIEEncryption:
		return rtEncryption(t, b)
	case rtIEKey:
		if len(b) == 2 {
			return []Field{rtF("秘匿鍵コード", "%04X", uint16(b[0])<<8|uint16(b[1]))}
		}
		return []Field{rtF("秘匿鍵", "%s（%d オクテット）", rtHex(b), len(b))}
	case rtIEPSID:
		return []Field{rtF("PS-ID", "%s", rtPSID(b))}
	case rtIEPSNumber:
		return rtPSNumber(b)
	case rtIELevel:
		return []Field{rtF("受信レベル", "%s", rtLevel(b[0]))}
	case rtIEReportCond:
		return rtReportCond(b)
	case rtIESCH:
		f := []Field{rtF("SCH 種別", "%s", rtSCHType(b[0]&7))}
		if v := b[0] & 7; v == 6 || v == 7 {
			f = append(f, rtF("拡張 SCH 種別（オプション）", "0x%02X", b[1]))
		}
		return f
	case rtIESlot:
		return []Field{
			rtF("絶対スロット番号", "%d", b[0]>>5&3+1),
			rtF("相対スロット番号", "%d", b[0]&0x1F+1),
			rtF("移る先のスロット", "%d", rtNewSlot(b[0])),
		}
	case rtIETCHReassign:
		return rtTCHReassignFunc(b[0])
	case rtIETxPowerInfo:
		return []Field{
			rtF("送信出力制御機能", "%s", rtOnOff(b[0]&1 != 0, "有", "無")),
			rtF("自律送信出力制御機能", "%s", rtOnOff(b[0]&2 != 0, "有", "無")),
		}
	case rtIETxPowerReq:
		v := b[0] & 0x7F
		s := fmt.Sprintf("%ddB", v)
		if v > 32 {
			s = fmt.Sprintf("予約（%d）", v)
		}
		return []Field{rtF("送信出力制御要求", "%s %s", rtOnOff(b[0]&0x80 != 0, "増", "減"), s)}
	case rtIEVOXFunc:
		return rtVOXFunc(b[0])
	case rtIEZoneReport:
		return rtZoneReport(m, b)
	case rtIEPagingResp:
		return rtPagingRespType(m, b)
	case rtIEAddCap:
		return rtAddCap(b)
	case rtIEAddIdent:
		var f []Field
		for _, o := range b {
			f = append(f, rtF("追加 TCH 識別", "%s", rtAddTCHIdent(o)))
		}
		return f
	case rtIEAddInfo:
		return rtAddInfo(m, b)
	case rtIEAutoTxPower:
		return rtAutoTxPower(m, b)
	case rtIEModulation:
		return rtModulation(m, t, b)
	}
	if id&0x80 != 0 {
		return []Field{rtF(rtIEName(id), "0x%02X", b[0])}
	}
	return []Field{rtF(rtIEName(id), "%s", rtHex(b))}
}

func rtLevel(v byte) string {
	if v >= 0x2C && v <= 0x72 {
		return fmt.Sprintf("%ddBμV", int(v)-34)
	}
	return fmt.Sprintf("範囲外 0x%02X", v)
}

func rtCarrier(n int) string {
	if hz := l1.CarrierHz(n); hz != 0 {
		return fmt.Sprintf("%d（%.3f MHz）", n, hz/1e6)
	}
	return fmt.Sprintf("予約 %d", n)
}

func rtCSID(b []byte) l1.CSID {
	var v uint64
	for _, x := range b[:5] {
		v = v<<8 | uint64(x)
	}
	return l1.CSID(v<<2 | uint64(b[5]&3))
}

func rtPSID(b []byte) l1.PSID {
	return l1.PSID(uint32(b[0])<<20 | uint32(b[1])<<12 | uint32(b[2])<<4 | uint32(b[3]&0x0F))
}

func rtArea(b []byte) []Field {
	f := []Field{
		rtF("待ち受けゾーン選択レベル", "%s", rtLevel(b[0])),
		rtF("待ち受けゾーン保持レベル", "%s", rtLevel(b[1])),
		rtF("再発呼型ハンドオーバ処理レベル", "%s", rtLevel(b[2])),
		rtF("再発呼型ハンドオーバ先ゾーン選択レベル", "%s", rtLevel(b[3])),
		rtF("TCH 切替型ハンドオーバ処理レベル", "%s", rtLevel(b[4])),
	}
	if b[5] <= 240 {
		f = append(f, rtF("チャネル切替 FER しきい値", "240 スロット中 %d", b[5]))
	} else {
		f = append(f, rtF("チャネル切替 FER しきい値", "予約 %d", b[5]))
	}
	f = append(f, rtF("BPSK エリア情報", "%ddBμV 引く", b[6]>>3&7))
	if n := b[6] & 7; n == 0 {
		f = append(f, rtF("エリア情報通知状態番号", "予約 0"))
	} else {
		f = append(f, rtF("エリア情報通知状態番号", "%d", n))
	}
	return f
}

func rtBroadcast(m *Message, b []byte) []Field {
	if len(b) < 13 {
		m.note("報知情報が短い（内容 %d オクテット。最低 13）", len(b))
	}
	if len(b) > 25 {
		m.note("報知情報が長い（内容 %d オクテット。最大 25）", len(b))
	}
	o := func(n int) (byte, bool) {
		if n-3 < len(b) {
			return b[n-3], true
		}
		return 0, false
	}
	var f []Field
	if v, ok := o(3); ok {
		f = append(f, rtF("LCCH インターバル値 n", "%d", v))
	}
	if v, ok := o(4); ok {
		f = append(f, rtF("着信群分けファクタ nGROUP", "%d", v>>4), rtF("一斉呼出エリア番号長 nP", "%s", rtNP(v&0xF)))
	}
	if v, ok := o(5); ok {
		f = append(f,
			rtF("第 2 システム情報報知使用方法", "%s", rtOnOff(v&0x40 != 0, "第 2 版以降", "第 1 版")),
			rtF("同一着信群数 nSG", "%d", v>>3&7),
			rtF("バッテリーセービング周期最大値 nBS", "%d", v&7))
	}
	if v, ok := o(6); ok {
		f = append(f, rtF("PCH 数 nPCH", "%d", v>>3&7), rtF("フレーム基本単位長 nSUB", "%d", v&7))
		if v>>6 != 0 {
			f = append(f, rtF("オクテット 6 のオプション", "%d", v>>6))
		}
	}
	if v, ok := o(7); ok && v != 0 {
		f = append(f, rtF("オクテット 7（オプション）", "0x%02X", v))
	}
	if v, ok := o(8); ok {
		var s []string
		if v&0x08 != 0 {
			s = append(s, "システム情報")
		}
		if v&0x10 != 0 {
			s = append(s, "第 2 システム情報")
		}
		if v&0x20 != 0 {
			s = append(s, "オプション情報")
		}
		if len(s) == 0 {
			s = append(s, "無")
		}
		f = append(f,
			rtF("報知状態指示", "%s", strings.Join(s, "・")),
			rtF("上り LCCH タイミング", "%d", v>>2&1),
			rtF("制御用キャリア構成", "%s", rtCtlCarrier(v&3)))
	}
	if v, ok := o(9); ok {
		f = append(f, rtF("グローバル定義情報パターン", "%s", rtGlobalPattern(v&0xF)))
		if v&0x10 != 0 {
			f = append(f, rtF("偶奇識別", "%s", rtOnOff(v&0x20 != 0, "奇数番の着信群", "偶数番の着信群")))
		}
	}
	if v, ok := o(10); ok {
		lch := "標準（π/4 シフト QPSK 32kbit/s）"
		if x := v >> 5; x != 0 {
			lch = fmt.Sprintf("%d（%s）", x, rtOnOff(x >= 6, "オプション", "予約"))
		}
		f = append(f, rtF("LCH 種別", "%s", lch), rtF("LCH プロトコル種別", "%d", v>>3&3))
		if v>>3&3 == 0 {
			f = append(f,
				rtF("RT 機能要求", "%s", rtOnOff(v&2 != 0, "省略可能", "必須")),
				rtF("MM 機能要求", "%s", rtOnOff(v&1 != 0, "省略可能", "必須")))
		}
	}
	if v, ok := o(11); ok {
		f = append(f, rtF("CC プロトコル種別", "%d", v>>6), rtF("CS 情報", "0x%02X", v&0x3F))
	}
	o12, ok12 := o(12)
	o13, ok13 := o(13)
	if ok12 && ok13 {
		f = append(f, rtF("オクテット 12・13", "%02X %02X", o12, o13))
	}
	if v, ok := o(14); ok {
		f = append(f, rtF("無線チャネル使用規制情報", "0x%X", v>>4), rtF("アクセス周期間隔", "%d", v&0xF))
	}
	if v, ok := o(15); ok {
		f = append(f, rtF("報知メッセージ状態番号 m1", "%d", v>>3&7), rtF("オクテット 12・13 使用指定", "%d", v&3))
	}
	o16, ok16 := o(16)
	o17, ok17 := o(17)
	if ok16 && ok17 {
		f = append(f, rtF("国番号", "0x%04X", uint16(o16)<<8|uint16(o17)))
	}
	if v, ok := o(18); ok {
		f = append(f, rtF("システム種別", "0x%02X", v))
	}
	if v, ok := o(19); ok {
		f = append(f, rtF("RT・MM プロトコルバージョン", "0x%02X", v))
	}
	if v, ok := o(20); ok {
		f = append(f, rtF("マルチスロット数", "%d", v&3))
		if v&4 != 0 {
			f = append(f, rtF("変調方式ビット（公衆用）", "1"))
		}
	}
	if v, ok := o(21); ok {
		f = append(f, rtF("報知メッセージ状態番号 m2", "%d", v>>3&7), rtF("一斉呼出エリア種別", "%d", v&7))
	}
	if len(b) > 19 {
		end := len(b)
		if end > 24 {
			end = 24
		}
		f = append(f, rtF("オクテット 22〜26（オプション情報）", "%s", rtHex(b[19:end])))
	}
	if v, ok := o(27); ok {
		f = append(f, rtF("報知メッセージ状態番号 m3", "%d", v>>3&7))
	}
	return f
}

func rtNP(v byte) string {
	switch {
	case v <= 2:
		return fmt.Sprintf("オプション（%d）", v)
	case v <= 7:
		return fmt.Sprintf("%d", 2*int(v)+2)
	case v <= 12:
		return []string{"0", "1", "5", "9", "13"}[v-8]
	}
	return fmt.Sprintf("予約（%d）", v)
}

func rtCtlCarrier(v byte) string {
	return []string{"1LCCH（1 周波）", "2LCCH（2 周波・独立）", "2LCCH（2 周波・着信群が相互に関係）", "オプション"}[v&3]
}

func rtGlobalPattern(v byte) string {
	if v&1 != 0 {
		return fmt.Sprintf("予約（%d）", v)
	}
	return fmt.Sprintf("%d", v>>1)
}

func rtCause(o byte) []Field {
	return []Field{
		rtF("生成源", "%s", rtOnOff(o&0x80 != 0, "CS 又は網", "PS")),
		rtF("理由", "%s", rtCauseText(o&0x7F)),
	}
}

var rtCauses = map[byte]string{
	0x00: "正常切断",
	0x0F: "その他の正常イベント",
	0x21: "空きチャネルなし（利用可能スロットなしを含む）",
	0x22: "利用可能チャネルなし",
	0x23: "有線側空き出線なし",
	0x24: "追加チャネルなし（スロット可変型通信可）",
	0x25: "利用可能変調方式なし",
	0x26: "変調方式切替不可",
	0x27: "変調方式切替非対応",
	0x29: "受信レベル劣化（指定チャネル利用不可を含む）",
	0x2A: "受信品質劣化（指定チャネル利用不可を含む）",
	0x2C: "装置異常",
	0x2D: "レート増加",
	0x2E: "レート減少",
	0x2F: "その他のリソース使用不可クラス（チャネル追加機能なしを含む）",
	0x4F: "その他のサービス未提供クラス（CS チャネル追加機能なしを含む）",
	0x51: "割当キャリア非対応（PS 側）",
	0x58: "チャネル追加機能なし（PS 側）",
	0x61: "メッセージ不良",
	0x66: "タイマ満了",
	0x6F: "その他の手順誤りクラス",
}

func rtCauseText(v byte) string {
	if s, ok := rtCauses[v]; ok {
		return s
	}
	if v >= 0x70 {
		return fmt.Sprintf("オプション 0x%02X", v)
	}
	class := []string{"正常", "予約", "リソース使用不可", "予約", "サービス未提供", "無効メッセージ", "手順誤り", "オプション"}[v>>4&7]
	return fmt.Sprintf("予約 0x%02X（%sクラス）", v, class)
}

func rtEncryption(t byte, b []byte) []Field {
	kind := b[0] >> 4
	var ks string
	switch {
	case kind == 0:
		ks = "秘話無"
	case kind == 1:
		ks = "標準秘話有"
	default:
		var s []string
		if kind&1 != 0 {
			s = append(s, "標準秘話有")
		}
		if kind&6 != 0 {
			s = append(s, fmt.Sprintf("予約ビット 0x%X", kind&6))
		}
		if kind&8 != 0 {
			s = append(s, "オプション")
		}
		ks = strings.Join(s, "・")
	}
	key := []string{"呼毎設定の鍵", "事前秘匿鍵（現状）", "事前秘匿鍵（更新）", "予約"}[b[0]>>2&3]
	f := []Field{rtF("秘話種別", "%s", ks), rtF("秘匿鍵種別", "%s", key)}
	if t == rtFuncReq || t == rtFuncResp {
		f = append(f, rtF("通信中秘話制御", "%s", rtOnOff(b[0]&2 != 0, "有", "無")))
	}
	enc := b[1] >> 4
	es := "暗号無"
	switch {
	case enc&8 != 0:
		es = fmt.Sprintf("オプション（0x%X）", enc)
	case enc != 0:
		es = fmt.Sprintf("予約（0x%X）", enc)
	}
	return append(f, rtF("秘匿鍵暗号種別", "%s", es))
}

func rtPSNumber(b []byte) []Field {
	svc := b[0] >> 4 & 7
	f := []Field{rtF("呼出サービス種別", "%s", rtCallService(svc, b[6]&0xF))}
	if s, ok := rtPSNumberString(b); ok {
		f = append(f, rtF("PS 番号", "%s", s))
	} else {
		f = append(f, rtF("PS 番号（生）", "%s", rtHex(b)))
	}
	return f
}

func rtCallService(svc, ext byte) string {
	switch svc {
	case 1:
		return "BCD13 桁以下"
	case 2:
		return "16 進 7 桁"
	case 3:
		return "16 進 13 桁"
	case 4:
		return "BCD13 桁以下（国内番号）"
	case 5:
		switch ext {
		case 2:
			return "拡張: BCD12 桁以下（自営用システム独自の番号計画）"
		case 4:
			return "拡張: CS 内付加サービスでの着信サービス"
		}
		return fmt.Sprintf("拡張: 予約 %d", ext)
	case 6, 7:
		return fmt.Sprintf("オプション（%d）", svc)
	}
	return "予約"
}

func rtPSNumberString(b []byte) (string, bool) {
	nib := []byte{b[0] & 0xF}
	for _, x := range b[1:7] {
		nib = append(nib, x>>4, x&0xF)
	}
	svc := b[0] >> 4 & 7
	switch svc {
	case 2:
		return rtHexDigits(nib[:7]), true
	case 3:
		return rtHexDigits(nib), true
	case 1, 4:
		return rtBCD(nib)
	case 5:
		return rtBCD(nib[:12])
	}
	return "", false
}

func rtHexDigits(n []byte) string {
	var sb strings.Builder
	for _, x := range n {
		fmt.Fprintf(&sb, "%X", x)
	}
	return sb.String()
}

func rtBCD(n []byte) (string, bool) {
	var sb strings.Builder
	for _, x := range n {
		switch {
		case x == 0:
			return sb.String(), true
		case x == 0xA:
			sb.WriteByte('0')
		case x <= 9:
			sb.WriteByte('0' + x)
		default:
			fmt.Fprintf(&sb, "[%X]", x)
		}
	}
	return sb.String(), true
}

func rtReportCond(b []byte) []Field {
	auto := "停止"
	if b[1] != 0 {
		auto = fmt.Sprintf("%d×100ms", b[1])
	}
	period := "停止"
	if b[2] != 0 {
		period = fmt.Sprintf("%ds", b[2])
	}
	return []Field{
		rtF("自律報告起動／停止しきい値", "%s", rtLevel(b[0])),
		rtF("自律報告時間間隔", "%s", auto),
		rtF("定期報告時間間隔", "%s", period),
	}
}

func rtSCHType(v byte) string {
	switch v {
	case 0:
		return "標準（π/4 シフト QPSK 32kbit/s）"
	case 1:
		return "予約（公衆用は π/4 シフト QPSK 16kbit/s）"
	case 3:
		return "予約（公衆用は π/4 シフト QPSK 32 又は 16kbit/s）"
	case 5:
		return "予約（拡張種別用）"
	case 6, 7:
		return fmt.Sprintf("オプション（%d）", v)
	}
	return fmt.Sprintf("予約（%d）", v)
}

func rtTCHReassignFunc(v byte) []Field {
	if v&0x80 != 0 {
		return []Field{rtF("TCH 切替機能種別", "オプション 0x%02X", v)}
	}
	names := []string{
		"CS 内キャリア内のスロット切替",
		"CS 内キャリア間のスロット切替",
		"一斉呼出エリア内他 CS への再発呼型接続",
		"一斉呼出エリア内他 CS への TCH 切替型接続",
		"一斉呼出エリア間他 CS への再発呼型接続",
		"一斉呼出エリア間他 CS への TCH 切替型接続",
		"他 CS への CS-ID 指定切替",
	}
	var f []Field
	for i, n := range names {
		f = append(f, rtF(n, "%s", rtOnOff(v>>i&1 != 0, "有", "無")))
	}
	return f
}

func rtVOXFunc(v byte) []Field {
	noise := v >> 2
	ns := "背景雑音情報無"
	switch {
	case noise&0x20 != 0:
		ns = fmt.Sprintf("オプション（0x%02X）", noise)
	case noise != 0:
		ns = fmt.Sprintf("予約（0x%02X）", noise)
	}
	return []Field{
		rtF("VOX 機能", "%s", []string{"無", "上りの VOX 機能有", "下りの VOX 機能有", "両方向の VOX 機能有"}[v&3]),
		rtF("背景雑音発生方式", "%s", ns),
	}
}

func rtZoneReport(m *Message, b []byte) []Field {
	if len(b)%7 != 0 {
		m.note("ゾーン状態報告の内容長 %d が 7 の倍数でない", len(b))
	}
	var f []Field
	for i := 0; i+7 <= len(b); i += 7 {
		c := rtCSID(b[i : i+6])
		f = append(f, rtF(fmt.Sprintf("ゾーン %d", i/7+1), "CS-ID %s %s", c.Hex(), rtLevel(b[i+6])))
	}
	return f
}

func rtPagingRespType(m *Message, b []byte) []Field {
	svc := b[0] >> 4 & 7
	var f []Field
	switch svc {
	case 5:
		ext := b[0] & 0xF
		es := fmt.Sprintf("予約 %d", ext)
		switch ext {
		case 1:
			es = "全 PS への呼出サービスへの応答"
		case 4:
			es = "全 PS への呼出サービス（CS 内付加サービス）への応答"
		}
		f = append(f, rtF("着信応答種別", "%s", es))
	case 6, 7:
		f = append(f, rtF("着信応答種別", "オプション 0x%02X", b[0]&0x7F))
	default:
		f = append(f, rtF("着信応答種別", "呼出サービス種別 予約 %d", svc))
	}
	if b[0]&0x80 == 0 {
		if len(b) < 2 {
			m.note("着信応答種別のオクテット 3a が無い")
			return f
		}
		x := b[1]
		f = append(f,
			rtF("システム通知", "%s", rtOnOff(x&8 != 0, "システム保留", "一斉着信")),
			rtF("着信応答内容", "%s", []string{"不定", "外線1", "外線2", "ドアA", "ドアB", "内線1", "内線2", "オプション"}[x&7]))
	} else if len(b) > 1 {
		m.note("着信応答種別のオクテット 3 が最後（拡張ビット 1）なのに続きがある")
	}
	return f
}

func rtAddCap(b []byte) []Field {
	names := []string{
		"同一キャリア・隣接スロットの TCH 追加",
		"任意のキャリア・1 つ離れのスロットの TCH 追加",
		"任意のキャリア・非同一のスロットの TCH 追加",
		"任意のキャリア・任意のスロットの TCH 追加",
	}
	var f []Field
	for i, n := range names {
		f = append(f, rtF(n, "%s", rtOnOff(b[0]>>i&1 != 0, "有", "無")))
	}
	return append(f,
		rtF("スロット可変型通信機能", "%s", rtOnOff(b[1]&1 != 0, "有", "無")),
		rtF("追加チャネル使用時の TCH 切替", "%s", rtOnOff(b[2]&1 != 0, "有", "無")),
		rtF("追加チャネル使用時の他 CS への再発呼型 TCH 切替", "%s", rtOnOff(b[2]&2 != 0, "有", "無")))
}

func rtAddTCHIdent(o byte) string {
	if o&3 == 1 {
		return "第 2 通信チャネル"
	}
	return fmt.Sprintf("予約 %d", o&3)
}

func rtAddInfo(m *Message, b []byte) []Field {
	var f []Field
	for i := 0; i < len(b); {
		n := 3
		if b[i]&0x80 != 0 {
			n = 9
		}
		if i+n > len(b) {
			m.note("追加 TCH 情報が途中で切れている")
			break
		}
		g := b[i : i+n]
		s := fmt.Sprintf("%s キャリア %s スロット %d（絶対 %d・相対 %d）", rtAddTCHIdent(g[0]), rtCarrier(int(g[1])),
			rtNewSlot(g[2]), g[2]>>5&3+1, g[2]&0x1F+1)
		if n == 9 {
			s += " CS-ID " + rtCSID(g[3:9]).Hex()
		}
		f = append(f, rtF("追加 TCH", "%s", s))
		i += n
	}
	return f
}

func rtAutoTxPower(m *Message, b []byte) []Field {
	if len(b) < 3 {
		m.note("自律送信出力制御情報が短い（内容 %d オクテット）", len(b))
		return []Field{rtF("自律送信出力制御情報", "%s", rtHex(b))}
	}
	db := func(v byte) string {
		v &= 0x7F
		if v > 64 {
			return fmt.Sprintf("予約（%d）", v)
		}
		return fmt.Sprintf("%ddB", v)
	}
	return []Field{
		rtF("自律送信出力制御起動レベル", "%s", db(b[0])),
		rtF("自律送信出力制御処理レベル", "%s", db(b[1])),
		rtF("自律送信出力制御幅", "%s", db(b[2])),
	}
}

func rtModulation(m *Message, t byte, b []byte) []Field {
	if t == rtModReassign && len(b) != 1 {
		m.note("変調方式切替指示の変調方式は 1 つだけのはずが %d", len(b))
	}
	var s []string
	for _, x := range b {
		v := x & 0x1F
		switch {
		case v == 0:
			s = append(s, "π/4 シフト QPSK")
		case v == 1:
			s = append(s, "D8PSK")
		case v == 2:
			s = append(s, "16QAM")
		case v < 16:
			s = append(s, fmt.Sprintf("予約（%d）", v))
		default:
			s = append(s, fmt.Sprintf("オプション（%d）", v))
		}
	}
	return []Field{rtF("変調方式", "%s", strings.Join(s, "・"))}
}

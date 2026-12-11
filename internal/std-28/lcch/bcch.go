package lcch

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)


var (
	npPrivate = [16]int{-1, -1, -1, 8, 10, 12, 14, 16, 0, 1, 5, 9, 13, -1, -1, -1}
	npPublic  = [16]int{-1, 4, 6, 8, 10, 12, 14, 16, 17, 18, 19, 20, 21, 22, 23, 24}
)

func NPBits(code int, public bool) int {
	if public {
		return npPublic[code&15]
	}
	return npPrivate[code&15]
}

func parseRadio(m *Message, ctx *Context) {
	pub := ctx.public()
	r := &RadioInfo{GlobalPattern: -1, Raw: hexOctets(m.Octets)}
	m.Radio = r

	r.Interval = m.bits(2, 8, 1)
	if r.Interval == 0 {
		m.add("LCCH インターバル値", "予約（0）")
	} else {
		m.add("LCCH インターバル値", "n=%d（%g ms）", r.Interval, 5*float64(r.Interval))
	}

	r.NGroup = m.bits(3, 8, 5)
	m.add("着信群分けファクタ", "%s", nOrNone("nGROUP", r.NGroup, "LCCH スーパーフレームを構成しない（オプション）"))
	r.NPCode = m.bits(3, 4, 1)
	r.NP = NPBits(r.NPCode, pub)
	m.add("一斉呼出エリア番号長", "%s", npText(r.NPCode, pub))

	if m.bits(4, 8, 8) != 0 {
		m.note("オクテット 4 のビット 8（予約）が 1")
	}
	r.Sys2Method = m.bits(4, 7, 7)
	switch {
	case pub:
		if r.Sys2Method != 0 {
			m.note("オクテット 4 のビット 7（公衆用は予約）が 1")
		}
	case r.Sys2Method == 1:
		m.add("第 2 システム情報報知使用方法", "RCR STD-28／第 2 版以降で示される方法")
	default:
		m.add("第 2 システム情報報知使用方法", "RCR STD-28／第 1 版で示される方法")
	}
	r.NSG = m.bits(4, 6, 4)
	m.add("同一着信群数", "%s", nOrNone("nSG", r.NSG, "LCCH スーパーフレームを構成しない（オプション）"))
	r.NBS = m.bits(4, 3, 1)
	m.add("バッテリーセービング周期最大値", "%s", nOrNone("nBS", r.NBS, "LCCH スーパーフレームを構成しない（オプション）"))

	r.NPCH = m.bits(5, 6, 4)
	if r.NPCH == 0 {
		m.add("PCH 数", "PCH がない（オプション）")
	} else {
		m.add("PCH 数", "nPCH=%d", r.NPCH)
	}
	r.NSub = m.bits(5, 3, 1)
	m.add("フレーム基本単位長", "%s", nOrNone("nSUB", r.NSub, "オプション（000）"))

	code := m.bits(7, 8, 7)
	m.absSlot(code)
	r.AbsSlot = code + 1
	st := m.bits(7, 6, 4)
	r.HasSys, r.HasSys2, r.HasOption = st&1 == 1, st>>1&1 == 1, st>>2&1 == 1
	var have []string
	if r.HasSys {
		have = append(have, "システム情報報知")
	}
	if r.HasSys2 {
		have = append(have, "第 2 システム情報報知")
	}
	if r.HasOption {
		if pub {
			have = append(have, "第 3 システム情報報知")
		} else {
			have = append(have, "オプション情報報知")
		}
	}
	if len(have) == 0 {
		m.add("報知状態指示", "無線チャネル情報報知のみ")
	} else {
		m.add("報知状態指示", "%s 有", strings.Join(have, "・"))
	}
	r.UplinkTiming = m.bits(7, 3, 3)
	r.CarrierConf = m.bits(7, 2, 1)
	m.add("制御用キャリア構成", "%s", carrierConfText(r.CarrierConf, pub))
	m.add("上り LCCH タイミング", "%s", uplinkTimingText(r.UplinkTiming, r.CarrierConf, pub))

	r.OffsetSlot = m.bits(5, 8, 7) + 1
	r.N1Offset = m.bits(6, 8, 1)
	valid := r.CarrierConf == 2 || (!pub && r.CarrierConf == 1)
	switch {
	case valid:
		m.add("noffset", "他方の制御用スロット: %g ms 後の TDMA フレームの第 %d スロット（n1offset=%d）",
			5*float64(r.N1Offset), r.OffsetSlot, r.N1Offset)
		dt := 5*float64(r.N1Offset) + 0.625*float64(r.OffsetSlot-r.AbsSlot)
		m.add("他制御用スロットまでの時間", "%g ms", dt)
	case m.bits(5, 8, 7) != 0 || r.N1Offset != 0:
		if pub {
			m.add("noffset", "全域予約（%s %02X）", bin(m.bits(5, 8, 7), 2), r.N1Offset)
		} else {
			m.add("noffset", "全域オプション（%s %02X）", bin(m.bits(5, 8, 7), 2), r.N1Offset)
		}
	}
	if r.CarrierConf == 1 || r.CarrierConf == 2 {
		if !pub {
			r.Carriers = []int{l1.PrivateControl1, l1.PrivateControl2}
			if r.CarrierConf == 2 {
				m.add("制御用キャリア", "f1=%s（奇数番の着信群）・f2=%s（偶数番の着信群）",
					carrierText(l1.PrivateControl1), carrierText(l1.PrivateControl2))
			} else {
				m.add("制御用キャリア", "%s・%s", carrierText(l1.PrivateControl1), carrierText(l1.PrivateControl2))
			}
		}
	}

	r.EvenOdd = m.bits(8, 6, 6)
	r.EvenOddUse = m.bits(8, 5, 5)
	if pub {
		if r.EvenOddUse == 1 {
			m.add("偶奇識別使用指定ビット", "制御用キャリア構成が（1 0）である")
			if r.CarrierConf != 2 {
				m.note("偶奇識別使用指定ビットが 1 なのに制御用キャリア構成が %s", bin(r.CarrierConf, 2))
			}
		} else {
			m.add("偶奇識別使用指定ビット", "制御用キャリア構成が（1 0）でない")
		}
		if r.EvenOddUse == 1 && r.CarrierConf == 2 {
			m.add("偶奇識別ビット", "%s", yesNo(r.EvenOdd == 1, "奇数番の着信群を送信する LCCH", "偶数番の着信群を送信する LCCH"))
		} else {
			m.add("偶奇識別ビット", "予約（%d）", r.EvenOdd)
		}
	} else if r.EvenOdd != 0 || r.EvenOddUse != 0 {
		m.add("偶奇識別ビット・使用指定ビット", "オプション（%d %d）", r.EvenOdd, r.EvenOddUse)
	}
	g := m.bits(8, 4, 1)
	if g&1 == 0 {
		r.GlobalPattern = g >> 1
		m.add("グローバル定義情報パターン", "%d", r.GlobalPattern)
	} else {
		m.add("グローバル定義情報パターン", "予約（%s）", bin(g, 4))
	}

	if r.Complete() {
		m.add("スーパーフレーム", "%d フレーム基本単位 × %d = %d スロット（%g ms）、着信群 %d、最大バッテリーセービング周期 %g ms",
			r.Units(), r.NSub, r.Slots(), r.SuperframeSec()*1000, r.Groups(), r.MaxBatterySavingSec()*1000)
		m.add("並び", "%s", r.Layout(false))
	}
	if r.NSub != 0 && r.NPCH != 0 && r.NSub < r.NPCH+1 {
		m.note("nSUB=%d < nPCH+1=%d（§4.2.7.2。BCCH（A）が入らない）", r.NSub, r.NPCH+1)
	}
	if !pub {
		r.checkPrivate(m)
	}
}

func nOrNone(name string, v int, none string) string {
	if v == 0 {
		return none
	}
	return fmt.Sprintf("%s=%d", name, v)
}

func npText(code int, public bool) string {
	np := NPBits(code, public)
	switch {
	case np >= 0 && !public && code == 8:
		return "nP=0（最初に捕捉したときだけ位置登録）"
	case np >= 0 && !public && code == 12:
		return "nP=13（付加 ID による固定一斉呼出エリア方式なら付加 ID の全ビット。CS ごとに位置登録）"
	case np >= 0:
		return fmt.Sprintf("nP=%d", np)
	case public:
		return "予約（" + bin(code, 4) + "）"
	case code <= 2:
		return "オプション（" + bin(code, 4) + "）"
	}
	return "予約（" + bin(code, 4) + "）"
}

func carrierConfText(v int, public bool) string {
	switch v {
	case 0:
		return "1LCCH のみ"
	case 1:
		if public {
			return "2LCCH・個々の LCCH が独立（公衆用は予約）"
		}
		return "2LCCH（2 周波）・個々の LCCH が独立"
	case 2:
		if public {
			return "2LCCH（1 周波）・PCH の着信群が相互に関係"
		}
		return "2LCCH（2 周波）・PCH の着信群が相互に関係"
	}
	if public {
		return "予約（11）"
	}
	return "オプション（11）"
}

func uplinkTimingText(t, conf int, public bool) string {
	const only = "下り LCCH の 2.5 ms 後の上りスロットでのみ"
	if conf == 3 {
		if public {
			return "予約（" + bin(t, 1) + "）"
		}
		return "オプション（" + bin(t, 1) + "）"
	}
	if t == 0 {
		if public && conf == 2 {
			return only + "（ハンドオーバ時以外は自着信群と偶奇識別の一致する LCCH）"
		}
		return only
	}
	switch conf {
	case 0:
		return "下り LCCH の TDMA スロットに対応する 5 ms 毎の上りスロット"
	case 2:
		if public {
			return "下り LCCH の TDMA スロットに対応する 5 ms 毎の上りスロット（ハンドオーバ時以外は自着信群と偶奇識別の一致する LCCH）"
		}
	}
	return "2.5 ms 後の TDMA フレームから奇数回目の TDMA フレームの 10 ms 毎の上りスロット（偶数回目は他方のキャリア。n は偶数）"
}

func (r *RadioInfo) checkPrivate(m *Message) {
	if r.Interval != 0 && (r.Interval < 25 || r.Interval > 60) {
		m.note("自営用の範囲外: n=%d（25≦n≦60）", r.Interval)
	}
	if r.NSub > 6 {
		m.note("自営用の範囲外: nSUB=%d（6 以下）", r.NSub)
	}
	if r.NGroup > 4 {
		m.note("自営用の範囲外: nGROUP=%d（4 以下）", r.NGroup)
	}
	if r.NBS > 4 {
		m.note("自営用の範囲外: nBS=%d（4 以下）", r.NBS)
	}
	x := 1
	if r.Related() {
		x = 2
	}
	if g := r.NGroup * r.NPCH * x; g > 8 {
		m.note("自営用の範囲外: nGROUP×nPCH×%d=%d（8 以下）", x, g)
	}
	if t := 5 * r.Interval * r.NSub * r.NGroup * r.NBS; t > 2500 {
		m.note("自営用の範囲外: 5ms×n×nSUB×nGROUP×nBS=%d ms（2,500 ms 以下）", t)
	}
	if r.UplinkTiming == 1 && (r.CarrierConf == 1 || r.CarrierConf == 2) && r.Interval%2 != 0 {
		m.note("上り LCCH が 10 ms 毎なのに n=%d が奇数", r.Interval)
	}
}

func parseSys(m *Message, ctx *Context) {
	pub := ctx.public()
	s := &SystemInfo{Versions: -1, Area: -1, RegGroups: -1}
	m.Sys = s

	s.LCHType = m.bits(2, 8, 6)
	m.add("LCH 種別", "%s", lchTypeText(s.LCHType, pub, false, true))
	s.LCHProto = m.bits(2, 5, 4)
	m.add("LCH プロトコル種別", "%s", lchProtoText(s.LCHProto, pub, true))
	ext := m.bits(2, 3, 1)
	switch {
	case s.LCHProto == 3 && !pub:
		m.add("拡張 LCH プロトコル種別", "全域オプション（%s）", bin(ext, 3))
	case s.LCHProto != 0:
		m.add("拡張 LCH プロトコル種別", "全域予約（%s）", bin(ext, 3))
	default:
		s.RTOptional, s.MMOptional = ext>>1&1 == 1, ext&1 == 1
		m.add("RT 機能要求", "%s", yesNo(s.RTOptional, "省略可能", "必須"))
		m.add("MM 機能要求", "%s", yesNo(s.MMOptional, "省略可能", "必須"))
		if ext>>2 != 0 {
			m.note("拡張 LCH プロトコル種別のビット 3（予約）が 1")
		}
	}

	proto := s.LCHProto
	if proto == 1 {
		proto = 2
	}
	s.CC = m.ccProto(proto, pub, true)
	s.CSInfo = m.bits(3, 6, 1)
	m.add("CS 情報", "%s", csInfoText(s.CSInfo, pub))
	s.Unusable = s.CSInfo>>4&1 == 1

	s.Restrict = m.bits(6, 8, 5)
	m.add("無線チャネル使用規制情報", "%s", restrictText(s.Restrict))
	ap := m.bits(6, 4, 1)
	s.AccessPeriod = 4 * ap
	if ap == 0 {
		m.add("アクセス周期間隔", "規制無し")
	} else {
		v := fmt.Sprintf("LCCH スーパーフレーム周期×%d", s.AccessPeriod)
		if r := ctx.radio(); r.Complete() {
			v += fmt.Sprintf("（%g ms）", r.SuperframeSec()*1000*float64(s.AccessPeriod))
		}
		m.add("アクセス周期間隔", "%s", v)
	}

	m.absSlot(m.bits(7, 8, 7))
	s.State = m.bits(7, 6, 4)
	m.add("報知メッセージ状態番号", "m1=%d", s.State)
	if m.bits(7, 3, 3) != 0 {
		m.note("オクテット 7 のビット 3（予約）が 1")
	}
	s.Use45 = m.bits(7, 2, 1)

	m.octets45(s, ctx)

	m.recvInstr(ctx)
}

func (m *Message) octets45(s *SystemInfo, ctx *Context) {
	pub := ctx.public()
	o4, o5 := m.bits(4, 8, 1), m.bits(5, 8, 1)
	np := -2
	if r := ctx.radio(); r != nil {
		np = r.NP
	}
	use := []string{"00", "01", "10", "11"}[s.Use45]
	if np == -1 && !pub {
		w := "全域予約"
		if ctx.radio().NPCode <= 2 {
			w = "全域オプション"
		}
		m.add("オクテット 4、5 使用指定", "%s（%s）", w, use)
		m.add("オクテット 4、5", "%s（%02X %02X）", w, o4, o5)
		return
	}
	versions := func() {
		s.Versions = o4 & 0x3F
		m.add("RT・MM プロトコルバージョン", "%s", versionsText(s.Versions))
		if pub && s.Versions&^1 != 0 {
			m.note("公衆用はバージョン 1 の有無だけ（ビット 2〜6 は予約）")
		}
		if o4>>6 != 0 {
			m.note("オクテット 4 のビット 8〜7（予約）が %s", bin(o4>>6, 2))
		}
	}
	reg := func(v, n int) {
		s.RegGroups, s.RegGroupBits = v, n
		m.add("規制群指定", "%s", regGroupsText(v, n))
	}
	switch s.Use45 {
	case 0:
		m.add("オクテット 4、5 使用指定", "オクテット 4: RT・MM プロトコルバージョン、オクテット 5: 規制群指定")
		versions()
		reg(o5, 8)
		if np > 0 && !pub {
			m.note("nP=%d なのに使用指定が 00（nP=0 のときのもの）", np)
		}
	case 1:
		m.add("オクテット 4、5 使用指定", "オクテット 4: 一斉呼出エリア番号、オクテット 5: 一斉呼出エリア番号・規制群指定")
		if pub {
			m.note("公衆用は使用指定 00 だけ（01 は予約）")
		}
		switch {
		case np == -2:
			m.add("一斉呼出エリア番号・規制群指定", "nP 不明（%02X %02X）", o4, o5)
		case np <= 0:
			m.note("nP=%d に使用指定 01 は使えない", np)
			m.add("オクテット 4、5", "%02X %02X", o4, o5)
		case np < 8:
			s.Area = o4 >> (8 - np)
			m.add("一斉呼出エリア番号", "%d（%d ビット）", s.Area, np)
			if o4&(1<<(8-np)-1) != 0 {
				m.note("オクテット 4 のビット 1〜%d（予約）が 0 でない", 8-np)
			}
			reg(o5, 8)
		case np == 8:
			s.Area = o4
			m.add("一斉呼出エリア番号", "%d（8 ビット）", s.Area)
			reg(o5, 8)
		case np < 16:
			s.Area = o4<<(np-8) | o5>>(16-np)
			m.add("一斉呼出エリア番号", "%d（%d ビット）", s.Area, np)
			reg(o5&(1<<(16-np)-1), 16-np)
		case np == 16:
			s.Area = o4<<8 | o5
			m.add("一斉呼出エリア番号", "%d（16 ビット）", s.Area)
		default:
			m.note("nP=%d はオクテット 4・5 に入らない", np)
		}
	case 2:
		m.add("オクテット 4、5 使用指定", "オクテット 4: RT・MM プロトコルバージョン、オクテット 5: 一斉呼出エリア番号（規制群は全群が対象）")
		if pub {
			m.note("公衆用は使用指定 00 だけ（10 は予約）")
		}
		versions()
		switch {
		case np == -2:
			m.add("一斉呼出エリア番号", "nP 不明（%02X）", o5)
		case np <= 0 || np > 8:
			m.note("使用指定 10 は 0<nP≦8 のときだけ（nP=%d）", np)
			m.add("オクテット 5", "%02X", o5)
		default:
			s.Area = o5 >> (8 - np)
			m.add("一斉呼出エリア番号", "%d（%d ビット）", s.Area, np)
			if o5&(1<<(8-np)-1) != 0 {
				m.note("オクテット 5 のビット 1〜%d（予約）が 0 でない", 8-np)
			}
		}
	default:
		if pub {
			m.add("オクテット 4、5 使用指定", "予約（11）")
		} else {
			m.add("オクテット 4、5 使用指定", "オプション（11）")
		}
		m.add("オクテット 4、5", "%02X %02X", o4, o5)
	}
}

func csInfoText(v int, public bool) string {
	parts := []string{
		yesNo(v>>4&1 == 1, "当該 CS 使用不可（ゾーン選択不可）", "当該 CS 使用可（ゾーン選択可）"),
		yesNo(v>>3&1 == 1, "加入者データ書込み実施 CS 局", "加入者データ書込み非実施 CS 局"),
		yesNo(v>>2&1 == 1, "特定ユーザサービス CS 局", "非特定ユーザサービス CS 局"),
		yesNo(v>>1&1 == 1, "発信専用 CS 局（着信待受ゾーン選択不可）", "非発信専用 CS 局"),
		yesNo(v&1 == 1, "優先局", "一般 CS 局"),
	}
	s := strings.Join(parts, "・")
	if public && v&0x0F != 0 {
		s += "（ビット 4〜1 は公衆用では予約）"
	}
	if v>>5 != 0 {
		s += "（ビット 6 = 予約が 1）"
	}
	return s
}

func restrictText(v int) string {
	return strings.Join([]string{
		yesNo(v>>3&1 == 1, "優先局 PS 位置登録不可", "優先局 PS 位置登録可"),
		yesNo(v>>2&1 == 1, "優先局 PS 発呼不可", "優先局 PS 発呼可"),
		yesNo(v>>1&1 == 1, "一般局 PS 位置登録の規制有", "一般局 PS 位置登録の規制無"),
		yesNo(v&1 == 1, "一般局 PS 発呼の規制有", "一般局 PS 発呼の規制無"),
	}, "・")
}

func regGroupsText(v, n int) string {
	var g []string
	for i := 0; i < n; i++ {
		if v>>i&1 == 1 {
			g = append(g, fmt.Sprintf("%d", i+1))
		}
	}
	if len(g) == 0 {
		return fmt.Sprintf("規制無（%d 群）", n)
	}
	return fmt.Sprintf("%s 群規制有（%d 群）", strings.Join(g, "・"), n)
}

func RegGroup(key, groups int) int {
	if groups <= 0 {
		return 0
	}
	return key%groups + 1
}

func parseSys2(m *Message, ctx *Context) {
	pub := ctx.public()
	s := &System2{}
	m.Sys2 = s
	s.Country = uint16(m.bits(2, 8, 1)<<8 | m.bits(3, 8, 1))
	s.CountryText = CountryText(s.Country)
	if s.CountryText != "" {
		m.add("国番号", "%s（%04X）", s.CountryText, s.Country)
	} else {
		m.add("国番号", "%04X", s.Country)
	}
	s.Systems = m.bits(4, 8, 1)
	var sys []string
	for i, n := range []string{"公衆用システム（第 1 版に基づく自営用システムを含む）", "第 2 版及び第 3 版に基づく自営用システム",
		"システム種別 3（予約）", "システム種別 4（予約）"} {
		if s.Systems>>i&1 == 1 {
			sys = append(sys, n)
		}
	}
	if len(sys) == 0 {
		sys = append(sys, "なし")
	}
	m.add("システム種別", "%s", strings.Join(sys, "・"))
	if s.Systems>>4 != 0 {
		m.note("システム種別のビット 8〜5（予約）が %s", bin(s.Systems>>4, 4))
	}
	s.Versions = m.bits(5, 8, 1)
	m.add("RT・MM プロトコルバージョン", "%s", versionsText(s.Versions&0x3F))
	if s.Versions>>6 != 0 {
		m.note("オクテット 5 のビット 8〜7（予約）が %s", bin(s.Versions>>6, 2))
	}
	if x := m.bits(6, 8, 4); x != 0 {
		m.note("オクテット 6 のビット 8〜4（予約）が %s", bin(x, 5))
	}
	s.BPSK = m.bits(6, 3, 3) == 1
	if pub {
		m.add("変調方式", "%s", yesNo(s.BPSK, "π/2 シフト BPSK 対応局", "π/2 シフト BPSK 非対応局"))
	} else if s.BPSK {
		m.note("オクテット 6 のビット 3（自営用は予約）が 1")
	}
	s.MultiSlot = m.bits(6, 2, 1)
	switch s.MultiSlot {
	case 0:
		m.add("マルチスロット数", "1 スロット")
	case 1:
		m.add("マルチスロット数", "2 スロット")
	default:
		m.add("マルチスロット数", "予約（%s）", bin(s.MultiSlot, 2))
	}
	m.absSlot(m.bits(7, 8, 7))
	s.State = m.bits(7, 6, 4)
	m.add("報知メッセージ状態番号", "m2=%d", s.State)
	s.AreaMethods = m.bits(7, 3, 1)
	if pub {
		if s.AreaMethods != 0 {
			m.note("オクテット 7 のビット 3〜1（公衆用は予約）が %s", bin(s.AreaMethods, 3))
		}
	} else {
		var am []string
		for i, n := range []string{"システム情報報知による固定一斉呼出エリア方式", "PS 指定型一斉呼出エリア方式", "付加 ID による固定一斉呼出エリア方式"} {
			if s.AreaMethods>>i&1 == 1 {
				am = append(am, n)
			}
		}
		if len(am) == 0 {
			m.add("一斉呼出エリア種別", "なし")
			m.note("一斉呼出エリア方式が 1 つも無い（少なくとも 1 種類を保有する）")
		} else {
			m.add("一斉呼出エリア種別", "%s 有", strings.Join(am, "・"))
		}
	}
	m.recvInstr(ctx)
}

func CountryText(v uint16) string {
	var sb strings.Builder
	for i := 3; i >= 0; i-- {
		d := int(v >> (4 * i) & 15)
		switch {
		case d == 0 && sb.Len() == 0:
		case d == 10:
			sb.WriteByte('0')
		case d >= 1 && d <= 9:
			sb.WriteByte(byte('0' + d))
		default:
			return ""
		}
	}
	return sb.String()
}

func parseOption(m *Message, ctx *Context) {
	w := "オプション"
	if ctx.public() {
		w = "予約"
	}
	if x := m.Octets[1:6]; hexOctets(x) != "00 00 00 00 00" || !ctx.public() {
		m.add("オクテット 2〜6", "%s（%s）", w, hexOctets(x))
	}
	m.absSlot(m.bits(7, 8, 7))
	m.add("報知メッセージ状態番号", "m3=%d", m.bits(7, 6, 4))
	if x := m.bits(7, 3, 1); x != 0 {
		m.add("オクテット 7 のビット 3〜1", "%s（%s）", w, bin(x, 3))
	}
	m.recvInstr(ctx)
}

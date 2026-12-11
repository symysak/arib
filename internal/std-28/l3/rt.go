package l3

import (
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
)


type rtDir int

const (
	rtDown rtDir = iota
	rtUp
	rtBoth
)

func (d rtDir) String() string {
	switch d {
	case rtDown:
		return "下り"
	case rtUp:
		return "上り"
	}
	return "両方向"
}

func (d rtDir) allows(x l1.Dir) bool {
	switch d {
	case rtDown:
		return x == l1.Down
	case rtUp:
		return x == l1.Up
	}
	return true
}

type rtUse struct {
	id     int
	must   bool
	dir    rtDir
	bpsk   bool
	repeat bool
}

type rtMsg struct {
	name string
	dir  rtDir
	ies  []rtUse
}

const (
	rtIEDefReq     = 0x80
	rtIEEncCtl     = 0x90
	rtIEVOXCtl     = 0xB0
	rtIEZoneFunc   = 0xC0
	rtIEPSIDNotify = 0xD0
)

const (
	rtIEArea        = 0x01
	rtIEBroadcast   = 0x04
	rtIECarrier     = 0x05
	rtIECause       = 0x06
	rtIECondFunc    = 0x07
	rtIECSID        = 0x08
	rtIEEncryption  = 0x09
	rtIEKey         = 0x0D
	rtIEPSID        = 0x0E
	rtIEPSNumber    = 0x0F
	rtIELevel       = 0x10
	rtIEReportCond  = 0x12
	rtIESCH         = 0x13
	rtIESlot        = 0x14
	rtIETCHReassign = 0x15
	rtIETxPowerInfo = 0x16
	rtIETxPowerReq  = 0x17
	rtIEVOXFunc     = 0x18
	rtIEZoneReport  = 0x19
	rtIEPagingResp  = 0x1A
	rtIEAddCap      = 0x1B
	rtIEAddIdent    = 0x1C
	rtIEAddInfo     = 0x1D
	rtIEAutoTxPower = 0x1E
	rtIEModulation  = 0x1F
)

const (
	rtDefReq         = 0x01
	rtDefAck         = 0x02
	rtKeySet         = 0x03
	rtFuncReq        = 0x04
	rtFuncResp       = 0x05
	rtPagingResp     = 0x06
	rtZoneInfo       = 0x07
	rtPSRelease      = 0x21
	rtDisconnect     = 0x22
	rtDisconnectDone = 0x23
	rtCondInq        = 0x41
	rtCondReport     = 0x42
	rtEncCtl         = 0x43
	rtEncCtlAck      = 0x44
	rtTxPower        = 0x45
	rtTCHReassign    = 0x46
	rtTCHReject      = 0x47
	rtTCHReq         = 0x48
	rtVOX            = 0x49
	rtPSIDNotify     = 0x4A
	rtTCHReq2        = 0x4B
	rtAddAssign      = 0x4C
	rtAddReject      = 0x4D
	rtAddReq         = 0x4E
	rtAddReqInd      = 0x4F
	rtAddReqIndRej   = 0x50
	rtAddReReq       = 0x51
	rtModReassign    = 0x52
	rtModReject      = 0x53
	rtModReq         = 0x54
)

func rtM(id int, d rtDir) rtUse { return rtUse{id: id, must: true, dir: d} }
func rtO(id int, d rtDir) rtUse { return rtUse{id: id, dir: d} }

var rtMsgs = map[byte]rtMsg{
	rtDefReq:         {"定義情報要求", rtUp, []rtUse{rtM(rtIEDefReq, rtUp)}},
	rtDefAck:         {"定義情報応答", rtDown, []rtUse{rtO(rtIEArea, rtDown)}},
	rtKeySet:         {"秘匿鍵設定", rtUp, []rtUse{rtO(rtIEEncryption, rtUp), rtM(rtIEKey, rtUp)}},
	rtFuncReq:        {"機能要求", rtUp, []rtUse{rtO(rtIECondFunc, rtUp), rtO(rtIEEncryption, rtUp), rtO(rtIEPSIDNotify, rtUp), rtO(rtIETCHReassign, rtUp), rtO(rtIETxPowerInfo, rtUp), rtO(rtIEVOXFunc, rtUp), rtO(rtIEZoneFunc, rtUp), rtO(rtIEModulation, rtUp)}},
	rtFuncResp:       {"機能要求応答", rtDown, []rtUse{rtO(rtIECondFunc, rtDown), rtO(rtIEEncryption, rtDown), rtO(rtIEPSIDNotify, rtDown), rtO(rtIETCHReassign, rtDown), rtO(rtIETxPowerInfo, rtDown), rtO(rtIEVOXFunc, rtDown), rtO(rtIEZoneFunc, rtDown), rtO(rtIEAutoTxPower, rtDown), rtO(rtIEModulation, rtDown)}},
	rtPagingResp:     {"着呼応答", rtUp, []rtUse{rtM(rtIEPSNumber, rtUp), rtO(rtIEPagingResp, rtUp)}},
	rtZoneInfo:       {"ゾーン情報通知", rtDown, []rtUse{rtO(rtIEArea, rtDown), rtM(rtIEBroadcast, rtDown)}},
	rtPSRelease:      {"PS 解放", rtDown, []rtUse{rtM(rtIECause, rtDown), rtM(rtIECSID, rtDown), rtM(rtIEPSID, rtDown)}},
	rtDisconnect:     {"無線チャネル切断", rtDown, []rtUse{{id: rtIECause, must: true, dir: rtDown, bpsk: true}, {id: rtIECSID, must: true, dir: rtDown, bpsk: true}, rtM(rtIEPSID, rtDown)}},
	rtDisconnectDone: {"無線チャネル切断完了", rtUp, []rtUse{{id: rtIECSID, must: true, dir: rtUp, bpsk: true}, rtM(rtIEPSID, rtUp)}},
	rtCondInq:        {"無線状態問合", rtDown, []rtUse{rtM(rtIEReportCond, rtDown)}},
	rtCondReport:     {"無線状態報告", rtBoth, []rtUse{rtO(rtIELevel, rtBoth), rtO(rtIEZoneReport, rtUp)}},
	rtEncCtl:         {"秘話制御", rtBoth, []rtUse{rtM(rtIEEncCtl, rtBoth), rtO(rtIEKey, rtBoth)}},
	rtEncCtlAck:      {"秘話制御確認", rtBoth, []rtUse{rtM(rtIEEncCtl, rtBoth), rtO(rtIEKey, rtBoth)}},
	rtTxPower:        {"送信出力制御", rtBoth, []rtUse{rtM(rtIETxPowerReq, rtBoth)}},
	rtTCHReassign:    {"TCH 切替指示", rtDown, []rtUse{rtO(rtIECarrier, rtDown), rtO(rtIECSID, rtDown), rtO(rtIESCH, rtDown), rtO(rtIESlot, rtDown)}},
	rtTCHReject:      {"TCH 切替要求拒否", rtDown, []rtUse{rtM(rtIECause, rtDown)}},
	rtTCHReq:         {"TCH 切替要求", rtUp, []rtUse{rtO(rtIECarrier, rtUp), rtO(rtIECause, rtUp), {id: rtIECSID, dir: rtUp, repeat: true}, rtO(rtIESCH, rtUp), rtO(rtIESlot, rtUp)}},
	rtVOX:            {"VOX 制御", rtBoth, []rtUse{rtM(rtIEVOXCtl, rtBoth)}},
	rtPSIDNotify:     {"PS-ID 通知", rtBoth, []rtUse{rtO(rtIECSID, rtBoth), rtM(rtIEPSID, rtBoth)}},
	rtTCHReq2:        {"TCH 切替再要求", rtUp, []rtUse{rtO(rtIECarrier, rtUp), rtM(rtIECause, rtUp), {id: rtIECSID, dir: rtUp, repeat: true}, rtO(rtIESCH, rtUp), rtO(rtIESlot, rtUp)}},
	rtAddAssign:      {"TCH 追加割当", rtDown, []rtUse{rtO(rtIEAddCap, rtDown), rtM(rtIEAddInfo, rtDown)}},
	rtAddReject:      {"TCH 追加拒否", rtDown, []rtUse{rtM(rtIECause, rtDown), rtO(rtIEAddIdent, rtDown)}},
	rtAddReq:         {"TCH 追加要求", rtUp, []rtUse{rtO(rtIEAddCap, rtUp), rtO(rtIEAddIdent, rtUp)}},
	rtAddReqInd:      {"TCH 追加要求指示", rtDown, []rtUse{rtO(rtIEAddIdent, rtDown)}},
	rtAddReqIndRej:   {"TCH 追加要求指示拒否", rtUp, []rtUse{rtM(rtIECause, rtUp), rtO(rtIEAddIdent, rtUp)}},
	rtAddReReq:       {"TCH 追加再要求", rtUp, []rtUse{rtM(rtIECause, rtUp), rtO(rtIEAddCap, rtUp), rtO(rtIEAddIdent, rtUp)}},
	rtModReassign:    {"変調方式切替指示", rtDown, []rtUse{rtM(rtIEModulation, rtDown)}},
	rtModReject:      {"変調方式切替拒否", rtDown, []rtUse{rtM(rtIECause, rtDown)}},
	rtModReq:         {"変調方式切替要求", rtUp, []rtUse{rtM(rtIEModulation, rtUp)}},
}

type rtIEDef struct {
	name string
	size int
}

var rtIEDefs = map[int]rtIEDef{
	rtIEDefReq:      {"定義情報要求", 1},
	rtIEEncCtl:      {"秘話制御情報", 1},
	rtIEVOXCtl:      {"VOX 制御情報", 1},
	rtIEZoneFunc:    {"ゾーン情報通知機能", 1},
	rtIEPSIDNotify:  {"PS-ID 通知制御情報", 1},
	rtIEArea:        {"エリア情報", 8},
	rtIEBroadcast:   {"報知情報", 0},
	rtIECarrier:     {"キャリア番号", 2},
	rtIECause:       {"理由表示", 2},
	rtIECondFunc:    {"無線状態報告機能", 2},
	rtIECSID:        {"CS-ID", 7},
	rtIEEncryption:  {"秘話種別", 3},
	rtIEKey:         {"秘匿鍵設定", 0},
	rtIEPSID:        {"PS-ID", 5},
	rtIEPSNumber:    {"PS 番号", 8},
	rtIELevel:       {"受信レベル", 2},
	rtIEReportCond:  {"報告条件情報", 4},
	rtIESCH:         {"SCH 種別", 3},
	rtIESlot:        {"スロット番号", 2},
	rtIETCHReassign: {"TCH 切替", 2},
	rtIETxPowerInfo: {"送信出力制御情報", 2},
	rtIETxPowerReq:  {"送信出力制御要求", 2},
	rtIEVOXFunc:     {"VOX 機能情報", 2},
	rtIEZoneReport:  {"ゾーン状態報告", 0},
	rtIEPagingResp:  {"着信応答種別", 0},
	rtIEAddCap:      {"追加 TCH 割当機能", 4},
	rtIEAddIdent:    {"追加 TCH 区分", 0},
	rtIEAddInfo:     {"追加 TCH 情報", 0},
	rtIEAutoTxPower: {"自律送信出力制御情報", 0},
	rtIEModulation:  {"変調方式", 0},
}

func rtIEName(id int) string {
	if d, ok := rtIEDefs[id]; ok {
		return d.name
	}
	switch {
	case id >= 0xA0 && id <= 0xAF:
		return fmt.Sprintf("単数オクテット情報要素（タイプ 2）0x%02X（予約）", id)
	case id >= 0x80:
		return fmt.Sprintf("単数オクテット情報要素 0x%X（予約）", id>>4)
	case id >= 0x40:
		return fmt.Sprintf("情報要素 0x%02X（オプション）", id)
	}
	return fmt.Sprintf("情報要素 0x%02X（予約）", id)
}

type rtIEPiece struct {
	id    int
	body  []byte
	raw   []byte
	empty bool
}

func parseRT(m *Message, b []byte, dir l1.Dir) {
	m.Type = b[1]
	if b[1]&0x80 != 0 {
		m.note("メッセージ種別のビット 8 が 1（規格は 0）")
	}
	t := b[1] & 0x7F
	def, ok := rtMsgs[t]
	switch {
	case ok:
		m.Name = def.name
	case t >= 0x60:
		m.Name = fmt.Sprintf("オプション用のメッセージ 0x%02X", t)
	default:
		m.Name = fmt.Sprintf("予約のメッセージ種別 0x%02X", t)
	}
	if ok && !def.dir.allows(dir) {
		m.note("%s は%sのメッセージだが %s で受けた", def.name, def.dir, dir)
	}

	pieces := rtSplit(m, b[2:])
	if ok {
		rtCheck(m, def, pieces, dir)
	}
	for i := range pieces {
		p := &pieces[i]
		ie := IE{ID: p.id, Name: rtIEName(p.id), Raw: p.raw}
		if p.empty {
			ie.Fields = []Field{{ie.Name, "内容長 0（無いものとみなす）"}}
			if p.id == rtIEModulation && t == rtFuncResp {
				ie.Fields = []Field{{ie.Name, "内容長 0 = CS は変調方式切替に未対応"}}
			}
		} else {
			ie.Fields = rtDecodeIE(m, t, p.id, p.body)
		}
		m.IEs = append(m.IEs, ie)
	}
	if ok {
		rtExtract(m, t, pieces)
	}
}

func rtSplit(m *Message, b []byte) []rtIEPiece {
	var out []rtIEPiece
	for pos := 0; pos < len(b); {
		o := b[pos]
		if o&0x80 != 0 {
			id := int(o & 0xF0)
			if o&0x70 == 0x20 {
				id = int(o)
			}
			out = append(out, rtIEPiece{id: id, body: b[pos : pos+1], raw: b[pos : pos+1]})
			pos++
			continue
		}
		id := int(o)
		d, known := rtIEDefs[id]
		if known && d.size > 0 {
			if pos+d.size > len(b) {
				m.note("%s が途中で切れている（%d オクテットのはずが %d）", d.name, d.size, len(b)-pos)
				return out
			}
			out = append(out, rtIEPiece{id: id, body: b[pos+1 : pos+d.size], raw: b[pos : pos+d.size]})
			pos += d.size
			continue
		}
		if !known {
			m.note("%s は長さが分からないのでタイプ 1（内容長つき）とみなした", rtIEName(id))
		}
		if pos+2 > len(b) {
			m.note("%s の内容長が無い", rtIEName(id))
			return out
		}
		n := int(b[pos+1])
		if pos+2+n > len(b) {
			m.note("%s が途中で切れている（内容長 %d・残り %d）", rtIEName(id), n, len(b)-pos-2)
			return out
		}
		out = append(out, rtIEPiece{id: id, body: b[pos+2 : pos+2+n], raw: b[pos : pos+2+n], empty: n == 0})
		pos += 2 + n
	}
	return out
}

func rtCheck(m *Message, def rtMsg, pieces []rtIEPiece, dir l1.Dir) {
	uses := map[int]rtUse{}
	for _, u := range def.ies {
		uses[u.id] = u
	}
	count := map[int]int{}
	last := -1
	for _, p := range pieces {
		u, ok := uses[p.id]
		if !ok {
			m.note("%s は %s に無い情報要素", rtIEName(p.id), def.name)
		} else if !u.dir.allows(dir) {
			m.note("%s は %s では%sだけ", rtIEName(p.id), def.name, u.dir)
		}
		if p.id&0x80 != 0 {
			if count[p.id] > 0 {
				m.note("%s が重複している", rtIEName(p.id))
			}
			count[p.id]++
			continue
		}
		switch {
		case p.id < last:
			m.note("%s が識別子の小さい順に並んでいない", rtIEName(p.id))
		case p.id == last && !u.repeat:
			m.note("%s が重複している", rtIEName(p.id))
		}
		last = p.id
		if !p.empty {
			count[p.id]++
		}
	}
	for _, u := range def.ies {
		if u.must && count[u.id] == 0 {
			if u.bpsk {
				m.note("必須の %s が無い（π/2 シフト BPSK 通信時は省略してよい）", rtIEName(u.id))
			} else {
				m.note("必須の %s が無い", rtIEName(u.id))
			}
		}
	}
}

func rtFind(pieces []rtIEPiece, id int) *rtIEPiece {
	for i := range pieces {
		if pieces[i].id == id && !pieces[i].empty {
			return &pieces[i]
		}
	}
	return nil
}

func rtExtract(m *Message, t byte, pieces []rtIEPiece) {
	switch t {
	case rtPSRelease, rtDisconnect, rtDisconnectDone:
		m.Release = true
	case rtTCHReassign:
		rtExtractReassign(m, pieces)
	case rtAddAssign:
		if p := rtFind(pieces, rtIEAddInfo); p != nil && len(p.body) >= 3 {
			c := int(p.body[1])
			slot := rtNewSlot(p.body[2])
			what := "TCH 追加（" + rtAddTCHIdent(p.body[0]) + "）"
			if p.body[0]&0x80 != 0 && len(p.body) >= 9 {
				what += " CS-ID " + rtCSID(p.body[3:9]).Hex()
			}
			m.Assign = &Assign{Carrier: c, Slot: slot, What: what}
			if l1.CarrierHz(c) == 0 {
				m.note("追加 TCH 情報のキャリア番号 %d は予約", c)
			}
		}
	}
	if p := rtFind(pieces, rtIEPSNumber); p != nil {
		if s, ok := rtPSNumberString(p.body); ok {
			m.PSNumber = s
		}
	}
	if p := rtFind(pieces, rtIEKey); p != nil {
		rtExtractKey(m, pieces, p)
	}
}

func rtExtractReassign(m *Message, pieces []rtIEPiece) {
	car := rtFind(pieces, rtIECarrier)
	slot := rtFind(pieces, rtIESlot)
	cs := rtFind(pieces, rtIECSID)
	sch := rtFind(pieces, rtIESCH)
	csText := ""
	if cs != nil {
		csText = " CS-ID " + rtCSID(cs.body).Hex()
	}
	if car == nil && slot == nil {
		if cs != nil {
			m.note("キャリア番号・スロット番号が無い = 再発呼（指定の CS へ）%s", csText)
		} else {
			m.note("キャリア番号・スロット番号・CS-ID が無い = 再発呼（PS が周辺の CS から選ぶ）")
		}
		return
	}
	a := &Assign{What: "TCH 切替" + csText}
	if car != nil {
		a.Carrier = int(car.body[0])
		if l1.CarrierHz(a.Carrier) == 0 {
			m.note("キャリア番号 %d は予約", a.Carrier)
		}
	} else {
		m.note("スロット番号だけでキャリア番号が無い（同じキャリアとみなした）")
	}
	if slot != nil {
		a.Slot = rtNewSlot(slot.body[0])
	} else {
		m.note("キャリア番号だけでスロット番号が無い")
	}
	if sch != nil {
		if v := sch.body[0] & 7; v != 0 {
			a.What += "（SCH 種別 " + rtSCHType(v) + "）"
		}
	}
	m.Assign = a
}

func rtNewSlot(o byte) int {
	abs := int(o>>5&3) + 1
	rel := int(o&0x1F) + 1
	return (abs+rel-2)%4 + 1
}

func rtExtractKey(m *Message, pieces []rtIEPiece, p *rtIEPiece) {
	if enc := rtFind(pieces, rtIEEncryption); enc != nil && len(enc.body) >= 2 && enc.body[1]>>4 != 0 {
		m.note("秘匿鍵暗号種別が暗号無でない（0x%X）ので秘匿鍵を鍵コードとして読まない", enc.body[1]>>4)
		return
	}
	if len(p.body) != 2 {
		m.note("秘匿鍵が %d オクテット（簡易秘話の鍵コードは 2 オクテット）", len(p.body))
		return
	}
	k := uint16(p.body[0])<<8 | uint16(p.body[1])
	m.Key = &k
}

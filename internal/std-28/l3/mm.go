package l3

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)


const (
	MMAuthRequest        = 0x01
	MMAuthResponse       = 0x02
	MMLocRegRequest      = 0x21
	MMLocRegAck          = 0x22
	MMLocRegReject       = 0x23
	MMLocRegAreaReport   = 0x24
	MMFunctionRequest    = 0x41
	MMFunctionRequestAck = 0x42
)

const (
	MMIEActiveAuth   = 0x80
	MMIEAuthCipher   = 0x05
	MMIEAuthType     = 0x06
	MMIEAuthRandom   = 0x07
	MMIECause        = 0x08
	MMIELocAreaRep   = 0x09
	MMIEPagingArea   = 0x0A
	MMIEPagingGroup  = 0x0B
	MMIEPSIdentity   = 0x0C
	MMIEReceptionLvl = 0x0D
)

type mmIEDef struct {
	name    string
	fixed   int
	private bool
}

var mmIEDefs = map[int]mmIEDef{
	MMIEActiveAuth:   {"通信中認証", 1, false},
	MMIEAuthCipher:   {"認証演算結果", 0, false},
	MMIEAuthType:     {"認証種別", 2, false},
	MMIEAuthRandom:   {"認証乱数", 0, false},
	MMIECause:        {"理由表示", 2, false},
	MMIELocAreaRep:   {"位置登録エリア報告", 0, true},
	MMIEPagingArea:   {"一斉呼出エリア", 2, true},
	MMIEPagingGroup:  {"着信群指定", 2, true},
	MMIEPSIdentity:   {"PS 番号", 8, false},
	MMIEReceptionLvl: {"受信レベル", 2, true},
}

type mmMsgDef struct {
	name    string
	dir     l1.Dir
	must    []int
	opt     []int
	repeat  int
	private bool
}

var mmMsgDefs = map[byte]mmMsgDef{
	MMAuthRequest:        {name: "認証要求", dir: l1.Down, must: []int{MMIEAuthType, MMIEAuthRandom}, repeat: -1},
	MMAuthResponse:       {name: "認証応答", dir: l1.Up, must: []int{MMIEAuthCipher}, repeat: -1},
	MMFunctionRequest:    {name: "機能要求", dir: l1.Up, opt: []int{MMIEAuthType, MMIEActiveAuth, MMIEPagingArea}, repeat: -1},
	MMFunctionRequestAck: {name: "機能要求応答", dir: l1.Down, opt: []int{MMIEAuthType, MMIEActiveAuth, MMIEPagingArea}, repeat: -1},
	MMLocRegAck:          {name: "位置登録受付", dir: l1.Down, opt: []int{MMIELocAreaRep, MMIEPagingGroup}, repeat: -1},
	MMLocRegAreaReport:   {name: "位置登録エリア報告", dir: l1.Up, must: []int{MMIELocAreaRep, MMIEReceptionLvl}, repeat: -1, private: true},
	MMLocRegReject:       {name: "位置登録拒否", dir: l1.Down, must: []int{MMIECause}, repeat: -1},
	MMLocRegRequest:      {name: "位置登録要求", dir: l1.Up, must: []int{MMIEPSIdentity}, repeat: MMIEPSIdentity},
}

func parseMM(m *Message, b []byte, dir l1.Dir) {
	if len(b) < 2 {
		m.Name = "（メッセージ種別が無い）"
		m.note("メッセージ種別が無い")
		return
	}
	m.Type = b[1]
	if m.Type&0x80 != 0 {
		m.note("メッセージ種別のビット 8 が 1（図 4.4.3.6.3－1 では 0）")
	}
	def, known := mmMsgDefs[m.Type]
	switch {
	case known:
		m.Name = def.name
	case m.Type&0xE0 == 0x60:
		m.Name = fmt.Sprintf("オプション用のメッセージ 0x%02X", m.Type)
	case m.Type >= 0x10 && m.Type <= 0x1F:
		m.Name = fmt.Sprintf("予約 0x%02X（公衆用では加入者データ書込み用）", m.Type)
	default:
		m.Name = fmt.Sprintf("予約 0x%02X", m.Type)
	}
	if known && def.dir != dir {
		m.note("%s は%s（%s で受けた）", def.name, mmDirName(def.dir), mmDirName(dir))
	}

	ies := mmSplitIEs(m, b[2:])
	m.IEs = ies
	for _, ie := range ies {
		if ie.ID == MMIEPSIdentity && len(ie.Raw) == 8 {
			if p, ok := mmParsePSIdentity(ie.Raw[1:]); ok {
				if m.PSNumber == "" {
					m.PSNumber = p.String()
				} else {
					m.PSNumber += "," + p.String()
				}
			}
		}
	}
	if known {
		mmCheck(m, def, ies)
	}
}

func mmDirName(d l1.Dir) string {
	if d == l1.Up {
		return "上り"
	}
	return "下り"
}

func mmSplitIEs(m *Message, b []byte) []IE {
	var ies []IE
	lastMulti := -1
	for i := 0; i < len(b); {
		o := b[i]
		if o&0x80 != 0 {
			ie := IE{Raw: []byte{o}}
			switch {
			case o&0xF0 == MMIEActiveAuth:
				ie.ID = MMIEActiveAuth
				ie.Name = "通信中認証"
				ie.Fields = mmActiveAuth(m, o)
			case o&0x70 == 0x20:
				ie.ID = int(o)
				ie.Name = fmt.Sprintf("単数オクテット情報要素（タイプ 2）0x%02X", o)
				ie.Fields = []Field{{ie.Name, "予約"}}
				m.note("予約の単数オクテット情報要素（タイプ 2）0x%02X", o)
			default:
				ie.ID = int(o & 0xF0)
				ie.Name = fmt.Sprintf("単数オクテット情報要素（タイプ 1）0x%X_", o>>4)
				ie.Fields = []Field{{ie.Name, fmt.Sprintf("予約 内容 0x%X", o&0x0F)}}
				m.note("予約の単数オクテット情報要素 0x%02X", o)
			}
			ies = append(ies, ie)
			i++
			continue
		}
		id := int(o)
		def, known := mmIEDefs[id]
		if lastMulti > id {
			m.note("複数オクテット情報要素の順が逆（0x%02X の後に 0x%02X。§4.4.3.6.3.4.1 は識別子の小さい順）", lastMulti, id)
		}
		lastMulti = id
		var n int
		if known && def.fixed > 0 {
			n = def.fixed
		} else {
			if i+1 >= len(b) {
				m.note("情報要素 0x%02X の内容長が無い", id)
				ies = append(ies, IE{ID: id, Name: mmIEName(id), Raw: append([]byte(nil), b[i:]...)})
				break
			}
			n = 2 + int(b[i+1])
			if !known {
				m.note("情報要素 0x%02X（%s）は長さの決まりを知らない。内容長を持つタイプ 1 とみなした", id, mmIEName(id))
			}
		}
		if i+n > len(b) {
			m.note("%s が途中で切れている（%d オクテットのはずが %d）", mmIEName(id), n, len(b)-i)
			n = len(b) - i
		}
		raw := append([]byte(nil), b[i:i+n]...)
		ie := IE{ID: id, Name: mmIEName(id), Raw: raw}
		ie.Fields = mmDecodeIE(m, id, raw)
		ies = append(ies, ie)
		i += n
	}
	return ies
}

func mmIEName(id int) string {
	if d, ok := mmIEDefs[id]; ok {
		return d.name
	}
	if id&0x40 != 0 {
		return fmt.Sprintf("オプション 0x%02X", id)
	}
	return fmt.Sprintf("予約 0x%02X", id)
}

func mmCheck(m *Message, def mmMsgDef, ies []IE) {
	count := map[int]int{}
	for _, ie := range ies {
		if d, ok := mmIEDefs[ie.ID]; ok && d.fixed == 0 && len(ie.Raw) == 2 && !mmContains(def.must, ie.ID) {
			continue
		}
		count[ie.ID]++
	}
	for _, id := range def.must {
		if count[id] == 0 {
			m.note("%s に必須の「%s」が無い", def.name, mmIEDefs[id].name)
		}
	}
	for id, c := range count {
		allowed := mmContains(def.must, id) || mmContains(def.opt, id)
		if _, ok := mmIEDefs[id]; !ok {
			continue
		}
		if !allowed {
			m.note("%s に「%s」は含まれない（表に無い情報要素）", def.name, mmIEDefs[id].name)
		} else if c > 1 && id != def.repeat {
			m.note("%s の「%s」が %d 個ある", def.name, mmIEDefs[id].name, c)
		}
	}
}

func mmContains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func mmDecodeIE(m *Message, id int, raw []byte) []Field {
	name := mmIEName(id)
	d, known := mmIEDefs[id]
	if known && d.fixed > 0 && len(raw) < d.fixed {
		return []Field{{name, "（切れている）" + mmHex(raw[1:])}}
	}
	switch id {
	case MMIEAuthCipher, MMIEAuthRandom:
		return mmVarBytes(m, name, raw)
	case MMIEAuthType:
		return []Field{{name, mmAuthType(raw[1])}}
	case MMIECause:
		return mmCause(raw[1])
	case MMIELocAreaRep:
		return mmLocAreaReport(m, raw)
	case MMIEPagingArea:
		return []Field{{name, mmPagingArea(raw[1])}}
	case MMIEPagingGroup:
		return mmPagingGroup(raw[1])
	case MMIEPSIdentity:
		p, ok := mmParsePSIdentity(raw[1:])
		if !ok {
			return []Field{{name, mmHex(raw[1:])}}
		}
		for _, n := range p.notes {
			m.note("PS 番号: %s", n)
		}
		return []Field{{"PS 番号", p.String()}, {"呼出サービス種別", p.KindText()}}
	case MMIEReceptionLvl:
		return []Field{{"受信レベル", mmLevel(raw[1])}}
	}
	if len(raw) >= 2 {
		return []Field{{name, mmHex(raw[2:])}}
	}
	return []Field{{name, ""}}
}

func mmHex(b []byte) string {
	var sb strings.Builder
	for _, x := range b {
		fmt.Fprintf(&sb, "%02X", x)
	}
	return sb.String()
}

func mmVarBytes(m *Message, name string, raw []byte) []Field {
	n := int(raw[1])
	body := raw[2:]
	if len(body) != n {
		m.note("%s の内容長 %d と実際の %d オクテットが合わない", name, n, len(body))
	}
	return []Field{{name, fmt.Sprintf("%s（%d オクテット）", mmHex(body), len(body))}}
}

func mmActiveAuth(m *Message, o byte) []Field {
	v := "通信中認証無"
	if o&0x01 != 0 {
		v = "通信中認証有"
	}
	if o&0x0E != 0 {
		v += fmt.Sprintf("（予約ビット 0x%X）", o>>1&7)
	}
	return []Field{{"通信中認証", v}}
}

func mmAuthType(v byte) string {
	if v == 0 {
		return "認証機能無"
	}
	var s []string
	if v&0x01 != 0 {
		s = append(s, "標準認証機能有（自営用は予約）")
	}
	if v&0x02 != 0 {
		s = append(s, "予約の認証機能（ビット 2）有")
	}
	if v&0x04 != 0 {
		s = append(s, "予約の認証機能（ビット 3）有")
	}
	if v&0x10 != 0 {
		s = append(s, "自営用標準認証手順有")
	}
	if v&0x20 != 0 {
		s = append(s, "予約の認証手順（ビット 6）有")
	}
	if v&0xC8 != 0 {
		s = append(s, fmt.Sprintf("オプション 0x%02X", v&0xC8))
	}
	return fmt.Sprintf("0x%02X %s", v, strings.Join(s, "・"))
}

func mmCause(v byte) []Field {
	src := "PS"
	if v&0x80 != 0 {
		src = "CS"
	}
	c := v & 0x7F
	var t string
	switch {
	case c == 0x00:
		t = "位置登録リトライ可"
	case c == 0x01:
		t = "位置登録リトライ不可"
	case c&0x70 == 0x00:
		t = fmt.Sprintf("予約（位置登録）0x%02X", c)
	case c&0x70 == 0x60:
		t = fmt.Sprintf("予約（加入者データ書込み用）0x%02X", c)
	case c&0x70 == 0x70:
		t = fmt.Sprintf("オプション 0x%02X", c)
	default:
		t = fmt.Sprintf("予約 0x%02X", c)
	}
	return []Field{{"理由表示", t}, {"生成源", src}}
}

func mmLevel(v byte) string {
	if v < 0x2C || v > 0x72 {
		return fmt.Sprintf("0x%02X（規定の 10〜80dBμV の外。値−34 なら %ddBμV）", v, int(v)-34)
	}
	return fmt.Sprintf("%ddBμV", int(v)-34)
}

func mmLocAreaReport(m *Message, raw []byte) []Field {
	n := int(raw[1])
	body := raw[2:]
	if len(body) != n {
		m.note("位置登録エリア報告の内容長 %d と実際の %d オクテットが合わない", n, len(body))
	}
	if len(body)%7 != 0 {
		m.note("位置登録エリア報告の長さ %d が 7 の倍数でない", len(body))
	}
	if len(body) > 49 {
		m.note("位置登録エリア報告の CS-ID が 7 個を超える（%d オクテット）", len(body))
	}
	if len(body) == 0 {
		return []Field{{"位置登録エリア報告", "（内容長 0）"}}
	}
	var f []Field
	for k := 0; k+7 <= len(body); k += 7 {
		e := body[k : k+7]
		var id uint64
		for _, x := range e[:5] {
			id = id<<8 | uint64(x)
		}
		id = id<<2 | uint64(e[5]&0x03)
		if e[5]&0xFC != 0 {
			m.note("位置登録エリア報告の予約ビットが 0 でない（0x%02X）", e[5])
		}
		cs := l1.CSID(id)
		f = append(f, Field{fmt.Sprintf("報告 CS-ID[%d]", k/7+1), fmt.Sprintf("%s（%s）", cs.Hex(), cs)},
			Field{fmt.Sprintf("受信レベル[%d]", k/7+1), mmLevel(e[6])})
	}
	return f
}

func mmPagingArea(v byte) string {
	if v&0x80 != 0 {
		return fmt.Sprintf("オプション 0x%02X", v)
	}
	yn := func(b byte) string {
		if v&b != 0 {
			return "有"
		}
		return "無"
	}
	s := fmt.Sprintf("BCCH(SYS) による固定一斉呼出エリア%s・PS 指定型一斉呼出エリア%s・付加 ID による固定一斉呼出エリア%s",
		yn(0x01), yn(0x02), yn(0x04))
	if v&0x78 != 0 {
		s += fmt.Sprintf("（予約ビット 0x%02X）", v&0x78)
	}
	return s
}

func mmPagingGroup(v byte) []Field {
	g := int(v & 0x7F)
	if v&0x80 == 0 {
		return []Field{{"着信群指定", "PS 番号の着信群分け数剰余（デフォルト）"},
			{"着信群番号", fmt.Sprintf("オプション 0x%02X", g)}}
	}
	t := "着信群無"
	if g != 0 {
		t = fmt.Sprintf("%d", g)
	}
	return []Field{{"着信群指定", "CS による着信群指定"}, {"着信群番号", t}}
}

type mmPSIdentity struct {
	kind   int
	ext    int
	digits string
	hex    bool
	hexVal uint64
	hexLen int
	notes  []string
}

func (p mmPSIdentity) String() string {
	if p.hex {
		return fmt.Sprintf("%0*X", p.hexLen, p.hexVal)
	}
	return p.digits
}

func (p mmPSIdentity) KindText() string {
	switch p.kind {
	case 0:
		return "予約（000）"
	case 1:
		return "BCD13 桁以下"
	case 2:
		return "16 進 7 桁（公衆用は予約）"
	case 3:
		return "16 進 13 桁"
	case 4:
		return "BCD13 桁以下の国内番号"
	case 5:
		switch p.ext {
		case 2:
			return "拡張: BCD12 桁以下（自営システム独自の番号計画）"
		case 4:
			return "拡張: CS 内付加サービスでの着信サービス"
		default:
			return fmt.Sprintf("拡張: 予約（%d）", p.ext)
		}
	default:
		return fmt.Sprintf("オプション（%d。公衆用は予約）", p.kind)
	}
}

func mmParsePSIdentity(c []byte) (mmPSIdentity, bool) {
	var p mmPSIdentity
	if len(c) < 7 {
		return p, false
	}
	if c[0]&0x80 != 0 {
		p.notes = append(p.notes, "オクテット 2 の予約ビットが 1")
	}
	p.kind = int(c[0] >> 4 & 7)
	switch p.kind {
	case 2:
		p.hex, p.hexLen = true, 7
		p.hexVal = uint64(c[0]&0x0F)<<24 | uint64(c[1])<<16 | uint64(c[2])<<8 | uint64(c[3])
		return p, true
	case 3:
		p.hex, p.hexLen = true, 13
		p.hexVal = uint64(c[0] & 0x0F)
		for _, x := range c[1:7] {
			p.hexVal = p.hexVal<<8 | uint64(x)
		}
		return p, true
	}
	nib := []byte{c[0] & 0x0F}
	for _, x := range c[1:7] {
		nib = append(nib, x>>4, x&0x0F)
	}
	n := 13
	if p.kind == 5 {
		n = 12
		p.ext = int(c[6] & 0x0F)
	}
	var sb strings.Builder
	for i, d := range nib[:n] {
		if d == 0 {
			for _, e := range nib[i:n] {
				if e != 0 {
					p.notes = append(p.notes, "フィラーの後に数字がある")
					break
				}
			}
			break
		}
		switch {
		case d == 0x0A:
			sb.WriteByte('0')
		case d <= 9:
			sb.WriteByte('0' + d)
		default:
			fmt.Fprintf(&sb, "[%X]", d)
		}
	}
	p.digits = sb.String()
	return p, true
}

func MMPagingGroup(ps []byte, nPCH, nGroup, x int) (int, error) {
	p, ok := mmParsePSIdentity(ps)
	if !ok {
		return 0, fmt.Errorf("PS 番号が短い（%d オクテット）", len(ps))
	}
	if nPCH <= 0 || nGroup <= 0 || x <= 0 {
		return 0, fmt.Errorf("nPCH・nGROUP・X は正の数（%d・%d・%d）", nPCH, nGroup, x)
	}
	var key int
	if p.hex {
		key = int(p.hexVal & 0xFFFF)
	} else {
		d := p.digits
		if len(d) > 4 {
			d = d[len(d)-4:]
		}
		for _, r := range d {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("PS 番号に 0〜9 以外がある（この場合は CS による着信群指定。図 4.4.3.6.12 の注）")
			}
			key = key*10 + int(r-'0')
		}
	}
	return key%(nPCH*nGroup*x) + 1, nil
}

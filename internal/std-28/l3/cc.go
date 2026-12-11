package l3

import (
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
)


func parseCC(m *Message, b []byte, dir l1.Dir) {
	if len(b) < 2 {
		m.Name = "（呼番号なし）"
		m.note("CC: 呼番号が無い")
		return
	}
	if b[1]&0xF0 != 0 {
		m.note("CC: 呼番号のオクテット 1 の予約ビットが 0 でない（0x%02X）", b[1])
	}
	crl := int(b[1] & 0x0F)
	p := 2
	switch crl {
	case 0:
		m.note("CC: 呼番号長 0（規格に無い。Q.931 のダミー呼番号）")
	case 1:
	case 2:
		m.note("CC: 呼番号長 2（予約。第 3 版までは 1 オクテットに限る）")
	default:
		m.note("CC: 呼番号長 %d（予約）", crl)
	}
	if p+crl > len(b) {
		m.Name = "（呼番号が途中で切れている）"
		m.note("CC: 呼番号が途中で切れている")
		return
	}
	if crl > 0 {
		m.HasCall = true
		m.CallFlag = b[p]&0x80 != 0
		v := int(b[p] & 0x7F)
		for i := 1; i < crl; i++ {
			v = v<<8 | int(b[p+i])
		}
		m.CallRef = v
	}
	p += crl
	if p >= len(b) {
		m.Name = "（メッセージ種別なし）"
		m.note("CC: メッセージ種別が無い")
		return
	}
	mt := b[p]
	p++
	m.Type = mt
	if mt&0x80 != 0 {
		m.note("CC: メッセージ種別のビット 8（拡張ビット）が 1")
	}
	spec, known := ccMsgSpecs[int(mt)]
	switch {
	case known:
		m.Name = ccMsgNames[int(mt)]
	case mt >= 0x64 && mt <= 0x6C:
		m.Name = fmt.Sprintf("オプション（0x%02X）", mt)
	default:
		m.Name = fmt.Sprintf("予約のメッセージ種別（0x%02X）", mt)
	}
	if known {
		if spec.dir == ccDownOnly && dir == l1.Up {
			m.note("CC: %s は下り（CS→PS）だけのメッセージ", m.Name)
		}
		if spec.dir == ccUpOnly && dir == l1.Down {
			m.note("CC: %s は上り（PS→CS）だけのメッセージ", m.Name)
		}
	}
	switch mt {
	case ccDISC, ccREL, ccRELCOMP:
		m.Release = true
	}

	ccParseIEs(m, b[p:], dir)

	if known {
		ccCheckIEs(m, spec, dir)
	}
}

func ccParseIEs(m *Message, b []byte, dir l1.Dir) {
	lock := 0
	once := -1
	lastID := -1
	bcSeen := false
	for p := 0; p < len(b); {
		cs := lock
		if once >= 0 {
			cs, once = once, -1
		}
		o := b[p]
		if o&0x80 != 0 {
			raw := b[p : p+1]
			p++
			if o&0x70 == 0x10 {
				ie := IE{ID: ieShift, Name: ccIENames[ieShift], Raw: append([]byte(nil), raw...)}
				n := int(o & 0x07)
				if o&0x08 != 0 {
					ie.Name = "非固定シフト"
					ie.Fields = []Field{{"非固定シフト", ccLook(ccShiftCS, n)}}
					m.note("CC: 非固定シフト（ビット 4 = 1）は STD-28 に無い（Q.931 の扱いで次の 1 つだけに使う）")
					once = n
				} else {
					ie.Fields = []Field{{"固定シフト", ccLook(ccShiftCS, n)}}
					if n == 0 {
						m.note("CC: コード群 0 への固定シフトは適用できない")
					} else if n <= lock {
						m.note("CC: 固定シフトが元のコード群（%d）より低いか同じコード群 %d へ（§4.4.3.7.3.5.2 (5)）", lock, n)
					}
					if n != lock {
						lastID = -1
					}
					lock = n
				}
				m.IEs = append(m.IEs, ie)
				continue
			}
			var id int
			if o&0x70 == 0x20 {
				id = int(o)
			} else {
				id = int(o & 0xF0)
			}
			if cs != 0 {
				id |= cs << 8
			}
			m.IEs = append(m.IEs, ccSingleIE(m, id, o, raw))
			continue
		}
		if p+2 > len(b) {
			m.note("CC: 情報要素 0x%02X の内容長が無い（途中で切れている）", o)
			m.IEs = append(m.IEs, IE{ID: int(o) | cs<<8, Name: ccIEName(int(o) | cs<<8), Raw: append([]byte(nil), b[p:]...)})
			return
		}
		l := int(b[p+1])
		end := p + 2 + l
		if end > len(b) {
			m.note("CC: 情報要素 0x%02X が途中で切れている（内容長 %d・残り %d）", o, l, len(b)-p-2)
			end = len(b)
		}
		id := int(o) | cs<<8
		if cs == lock && once < 0 {
			if id < lastID {
				m.note("CC: 情報要素の順序が規定（識別子の昇順）と違う（0x%02X の後に 0x%02X）", lastID&0xFF, id&0xFF)
			}
			lastID = id
		}
		content := b[p+2 : end]
		ie := IE{ID: id, Name: ccIEName(id), Raw: append([]byte(nil), b[p:end]...)}
		if len(content) == 0 {
			ie.Fields = []Field{{ie.Name, "内容長 0（無いものとみなす）"}}
		} else {
			ie.Fields = ccDecodeIE(m, id, content, dir, &bcSeen)
		}
		m.IEs = append(m.IEs, ie)
		p = end
	}
}

func ccIEName(id int) string {
	if s, ok := ccIENames[id]; ok {
		return s
	}
	cs := id >> 8
	switch cs {
	case 0:
		if id&0xF0 == 0 && id < 0x80 {
			return fmt.Sprintf("未定義の情報要素 0x%02X（理解が必要）", id)
		}
		return fmt.Sprintf("未定義の情報要素 0x%02X", id)
	case 5:
		return fmt.Sprintf("未定義の国内特有情報要素 0x%02X", id&0xFF)
	case 6:
		return fmt.Sprintf("網特有情報要素 0x%02X", id&0xFF)
	case 7:
		return fmt.Sprintf("ユーザ特有情報要素 0x%02X", id&0xFF)
	}
	return fmt.Sprintf("コード群 %d の情報要素 0x%02X", cs, id&0xFF)
}

func ccSingleIE(m *Message, id int, o byte, raw []byte) IE {
	ie := IE{ID: id, Name: ccIEName(id), Raw: append([]byte(nil), raw...)}
	switch id {
	case ieMoreData:
		ie.Fields = []Field{{"モアデータ", "続きあり"}}
	case ieSendComp:
		ie.Fields = []Field{{"送信完了", "あり"}}
	case ieRepeat:
		ie.Fields = []Field{{"繰り返し", ccLook(ccRepeatInd, int(o&0x0F))}}
	default:
		ie.Fields = []Field{{ie.Name, fmt.Sprintf("0x%02X", o)}}
		m.note("CC: 未定義の単数オクテット情報要素 0x%02X", o)
	}
	return ie
}

func ccCheckIEs(m *Message, spec ccMsgSpec, dir l1.Dir) {
	allowed := map[int]ccIESpec{}
	for _, s := range spec.ies {
		allowed[s.id] = s
	}
	count := map[int]int{}
	for _, ie := range m.IEs {
		if len(ie.Raw) == 2 && ie.ID&0x80 == 0 && ie.ID != ieShift {
			continue
		}
		count[ie.ID]++
		s, ok := allowed[ie.ID]
		if !ok {
			m.note("CC: %s は %s に規定の無い情報要素", ie.Name, m.Name)
			continue
		}
		if s.dir == ccUpOnly && dir == l1.Down {
			m.note("CC: %s の %s は上り（PS→CS）だけ", m.Name, ie.Name)
		}
		if s.dir == ccDownOnly && dir == l1.Up {
			m.note("CC: %s の %s は下り（CS→PS）だけ", m.Name, ie.Name)
		}
	}
	for _, s := range spec.ies {
		if s.mandatory && count[s.id] == 0 {
			m.note("CC: %s に必須の %s が無い", m.Name, ccIENames[s.id])
		}
	}
	for id, n := range count {
		lim := 1
		if r, ok := ccRepeatable[id]; ok {
			lim = r
		}
		if n > lim {
			m.note("CC: %s が %d 個（上限 %d）", ccIEName(id), n, lim)
		}
	}
	if count[ieBearer] > 1 && count[ieRepeat] == 0 {
		m.note("CC: 伝達能力が 2 つあるが繰り返し識別子が無い（優先度の低いものから並ぶ。表 4.4.3.7.12 注 17）")
	}
}

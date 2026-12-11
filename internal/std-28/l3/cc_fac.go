package l3

import (
	"fmt"
	"strings"
)


type ccTLV struct {
	tag  int
	cons bool
	val  []byte
}

func ccReadTLV(b []byte) (ccTLV, []byte, error) {
	if len(b) < 2 {
		return ccTLV{}, nil, fmt.Errorf("TLV が途中で切れている")
	}
	t := ccTLV{tag: int(b[0]), cons: b[0]&0x20 != 0}
	i := 1
	if b[0]&0x1F == 0x1F {
		for {
			if i >= len(b) {
				return ccTLV{}, nil, fmt.Errorf("タグが途中で切れている")
			}
			t.tag = t.tag<<8 | int(b[i])
			i++
			if b[i-1]&0x80 == 0 {
				break
			}
		}
	}
	if i >= len(b) {
		return ccTLV{}, nil, fmt.Errorf("長さが無い")
	}
	l := int(b[i])
	i++
	if l == 0x80 {
		return ccTLV{}, nil, fmt.Errorf("不定長形式（扱わない）")
	}
	if l > 0x80 {
		n := l & 0x7F
		if n > 2 || i+n > len(b) {
			return ccTLV{}, nil, fmt.Errorf("長形式の長さが読めない")
		}
		l = 0
		for k := 0; k < n; k++ {
			l = l<<8 | int(b[i+k])
		}
		i += n
	}
	if i+l > len(b) {
		return ccTLV{}, nil, fmt.Errorf("中身が途中で切れている（長さ %d・残り %d）", l, len(b)-i)
	}
	t.val = b[i : i+l]
	return t, b[i+l:], nil
}

func ccInt(b []byte) int {
	v := 0
	for i, x := range b {
		if i == 0 && x&0x80 != 0 {
			v = -1
		}
		v = v<<8 | int(x)
	}
	return v
}

func ccOID(b []byte) string {
	var arcs []string
	v := 0
	first := true
	for _, x := range b {
		v = v<<7 | int(x&0x7F)
		if x&0x80 != 0 {
			continue
		}
		if first {
			switch {
			case v < 40:
				arcs = append(arcs, "0", fmt.Sprint(v))
			case v < 80:
				arcs = append(arcs, "1", fmt.Sprint(v-40))
			default:
				arcs = append(arcs, "2", fmt.Sprint(v-80))
			}
			first = false
		} else {
			arcs = append(arcs, fmt.Sprint(v))
		}
		v = 0
	}
	return strings.Join(arcs, ".")
}

func ccOIDName(b []byte) string {
	h := ccHex(b)
	if s, ok := ccOIDs[h]; ok {
		return fmt.Sprintf("%s（%s）", s, ccOID(b))
	}
	if strings.HasPrefix(h, ccRCRErrorOIDPrefix) {
		return fmt.Sprintf("RCR で規定されるリターンエラー（%s）", ccOID(b))
	}
	return ccOID(b)
}

func ccFacility(m *Message, c []byte) []Field {
	prof := int(c[0] & 0x1F)
	f := []Field{{"プロトコルプロファイル", ccLook(ccProtoProfile, prof)}}
	if c[0]&0x80 == 0 {
		m.note("CC: ファシリティのオクテット 3 の拡張ビットが 0")
	}
	rest := c[1:]
	if prof != 0x11 {
		if len(rest) > 0 {
			f = append(f, Field{"PDU", ccHex(rest)})
		}
		return f
	}
	for len(rest) > 0 {
		t, r, err := ccReadTLV(rest)
		if err != nil {
			m.note("CC: ファシリティのコンポーネント: %v", err)
			f = append(f, Field{"コンポーネント（読めない）", ccHex(rest)})
			break
		}
		rest = r
		name, ok := ccCompTags[byte(t.tag)]
		if !ok || t.tag > 0xFF {
			f = append(f, Field{fmt.Sprintf("コンポーネント（タグ 0x%X）", t.tag), ccHex(t.val)})
			continue
		}
		f = append(f, Field{"コンポーネント", name})
		f = append(f, ccComponent(m, byte(t.tag), t.val)...)
	}
	return f
}

func ccComponent(m *Message, tag byte, b []byte) []Field {
	var f []Field
	nInt := 0
	for len(b) > 0 {
		t, r, err := ccReadTLV(b)
		if err != nil {
			m.note("CC: ファシリティのコンポーネントの中: %v", err)
			f = append(f, Field{"（読めない）", ccHex(b)})
			break
		}
		b = r
		switch {
		case t.tag == 0x02 && nInt == 0:
			nInt++
			f = append(f, Field{"インボーク識別子", fmt.Sprint(ccInt(t.val))})
		case t.tag == 0x05 && tag == 0xA4 && nInt == 0:
			nInt++
			f = append(f, Field{"インボーク識別子", "なし（NULL）"})
		case t.tag == 0x80 && tag == 0xA1:
			f = append(f, Field{"リンク識別子", fmt.Sprint(ccInt(t.val))})
		case t.tag == 0x06 && tag == 0xA3:
			f = append(f, Field{"エラー", ccOIDName(t.val)})
		case t.tag == 0x02 && tag == 0xA3:
			f = append(f, Field{"エラー", fmt.Sprintf("%s（Q.950・%d）", ccLook(ccQ950Errors, ccInt(t.val)), ccInt(t.val))})
		case t.tag == 0x06:
			f = append(f, Field{"オペレーション", ccOIDName(t.val)})
		case t.tag == 0x02:
			f = append(f, Field{"オペレーション（ローカル値）", fmt.Sprint(ccInt(t.val))})
		case tag == 0xA4 && t.tag >= 0x80 && t.tag <= 0x83:
			v := ccInt(t.val)
			f = append(f, Field{ccProblemTags[byte(t.tag)], fmt.Sprintf("%s（%d）", ccLook(ccProblems[byte(t.tag)], v), v)})
		case t.tag == 0x30 && tag == 0xA2:
			f = append(f, ccComponent(m, tag, t.val)...)
		case t.tag == 0x31 || t.tag == 0x30:
			f = append(f, ccArgs(m, t.val)...)
		default:
			f = append(f, ccGeneric(t)...)
		}
	}
	return f
}

func ccArgs(m *Message, b []byte) []Field {
	var f []Field
	for len(b) > 0 {
		t, r, err := ccReadTLV(b)
		if err != nil {
			m.note("CC: ファシリティのアーギュメント: %v", err)
			f = append(f, Field{"アーギュメント（読めない）", ccHex(b)})
			break
		}
		b = r
		switch t.tag {
		case 0x81:
			f = append(f, Field{"PB 信号", ccIA5(t.val)})
		case 0x82:
			v := ccInt(t.val)
			f = append(f, Field{"ハンドオーバ種別", ccLook(map[int]string{1: "再発呼型チャネル切替"}, v)})
		case 0x83:
			f = append(f, Field{"演算結果", ccHex(t.val)})
		case 0x84:
			if len(t.val) == 0 {
				break
			}
			s, pf := ccPSNumber(m, t.val)
			if s != "" && m.PSNumber == "" {
				m.PSNumber = s
			}
			f = append(f, pf...)
		case 0x40:
			v := t.val
			if len(v) >= 3 && v[0] == 0x6C && int(v[1]) == len(v)-2 {
				d, nf := ccNumber(m, "発番号", v[2:], true, false)
				if m.Calling == "" {
					m.Calling = d
				}
				f = append(f, nf...)
			} else {
				f = append(f, Field{"発番号（生）", ccHex(v)})
			}
		default:
			f = append(f, ccGeneric(t)...)
		}
	}
	return f
}

func ccGeneric(t ccTLV) []Field {
	if t.cons {
		var f []Field
		b := t.val
		for len(b) > 0 {
			u, r, err := ccReadTLV(b)
			if err != nil {
				return append(f, Field{fmt.Sprintf("タグ 0x%X の中（読めない）", t.tag), ccHex(b)})
			}
			b = r
			for _, x := range ccGeneric(u) {
				x.Name = fmt.Sprintf("0x%X/%s", t.tag, x.Name)
				f = append(f, x)
			}
		}
		if len(f) == 0 {
			f = append(f, Field{fmt.Sprintf("タグ 0x%X", t.tag), "（空）"})
		}
		return f
	}
	return []Field{{fmt.Sprintf("タグ 0x%X", t.tag), ccHex(t.val)}}
}

package lcch

import (
	"fmt"
	"strconv"
	"strings"
)


const (
	SvcNone   = 0
	SvcBCD13  = 1
	SvcHex7   = 2
	SvcHex13  = 3
	SvcBCDNat = 4
	SvcExt    = 5
)

const (
	ExtStop  = 0
	ExtAll   = 1
	ExtBCD12 = 2
	ExtCS    = 4
)

type Paging struct {
	Service int
	Ext     int
	Number  string
	Hex     bool
	All     bool
	Stop    bool
	CS      *CSService
}

type CSService struct {
	CallerIndex int
	MoreCaller              bool
	Caller                  string
	Lines                   [3]LineNotice
	OutsideBusy, InsideBusy bool
}

type LineNotice struct {
	System int
	Kind   int
}

var (
	systemNotice = [4]string{"回線種別報知なし", "回線使用中報知", "一斉着信", "システム保留"}
	lineKind     = [8]string{"不定", "外線 1", "外線 2", "ドア A", "ドア B", "内線 1", "内線 2", "オプション"}
)

func (p *Paging) GroupKey() int {
	if p == nil || p.Number == "" {
		return -1
	}
	if p.Hex {
		v, err := strconv.ParseUint(p.Number, 16, 64)
		if err != nil {
			return -1
		}
		return int(v & 0xFFFF)
	}
	return BCDKey(p.Number)
}

func BCDKey(digits string) int {
	v, n := 0, 0
	mul := 1
	for i := len(digits) - 1; i >= 0 && n < 4; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			continue
		}
		v += int(c-'0') * mul
		mul *= 10
		n++
	}
	return v
}

func (m *Message) nibble(k int) int {
	if k == 1 {
		return m.bits(1, 4, 1)
	}
	o := k/2 + 1
	if k%2 == 0 {
		return m.bits(o, 8, 5)
	}
	return m.bits(o, 4, 1)
}

func (m *Message) bcd(n int, what string) string {
	var sb strings.Builder
	filler := false
	for k := 1; k <= n; k++ {
		d := m.nibble(k)
		switch {
		case filler:
			if d != 0 {
				m.note("%s の第 %d 数字がフィラーの後なのに %s", what, k, bin(d, 4))
			}
		case d == 0:
			filler = true
		case d == 10:
			sb.WriteByte('0')
		case d <= 9:
			sb.WriteByte(byte('0' + d))
		default:
			sb.WriteByte('?')
			m.note("%s の第 %d 数字がオプションの符号 %s", what, k, bin(d, 4))
		}
	}
	return sb.String()
}

func parsePCH(m *Message, ctx *Context) {
	pub := ctx.public()
	p := &Paging{Ext: -1}
	m.Page = p
	if m.bits(1, 8, 8) != 0 {
		m.note("オクテット 1 のビット 8（予約）が 1")
	}
	p.Service = m.bits(1, 7, 5)
	switch p.Service {
	case SvcNone:
		m.add("呼出サービス種別", "呼出なし")
	case SvcBCD13, SvcBCDNat:
		if p.Service == SvcBCD13 {
			m.add("呼出サービス種別", "BCD 13 桁以下の PS 番号による呼出")
		} else {
			m.add("呼出サービス種別", "BCD 13 桁以下の国内番号の PS 番号による呼出")
		}
		p.Number = m.bcd(13, "PS 番号")
		m.add("PS 番号", "%s", p.Number)
	case SvcHex7:
		m.add("呼出サービス種別", "16 進 7 桁の PS 番号による呼出")
		if pub {
			m.note("16 進 7 桁は公衆用では予約")
		}
		v := uint64(m.bits(1, 4, 1))<<24 | uint64(m.bits(2, 8, 1))<<16 | uint64(m.bits(3, 8, 1))<<8 | uint64(m.bits(4, 8, 1))
		p.Number, p.Hex = fmt.Sprintf("%07X", v), true
		m.add("PS 番号", "%s（16 進）", p.Number)
	case SvcHex13:
		m.add("呼出サービス種別", "16 進 13 桁の PS 番号による呼出")
		v := uint64(m.bits(1, 4, 1))
		for o := 2; o <= 7; o++ {
			v = v<<8 | uint64(m.bits(o, 8, 1))
		}
		p.Number, p.Hex = fmt.Sprintf("%013X", v), true
		m.add("PS 番号", "%s（16 進）", p.Number)
		if pub {
			m.add("PS 番号（10 進）", "%d", v)
		}
	case SvcExt:
		m.add("呼出サービス種別", "拡張呼出サービス種別による呼出")
		if pub {
			m.note("拡張呼出サービス種別は公衆用では予約")
		}
		parseExtPaging(m, p)
	default:
		if pub {
			m.add("呼出サービス種別", "予約（%s）", bin(p.Service, 3))
		} else {
			m.add("呼出サービス種別", "オプション（%s）", bin(p.Service, 3))
		}
		m.add("中身", "%s", hexOctets(m.Octets[:7]))
	}
	if p.Number != "" {
		m.Paged = append(m.Paged, p.Number)
		if r := ctx.radio(); r != nil {
			if g := r.GroupOf(p.GroupKey()); g > 0 {
				m.add("着信群", "%d（%d MOD %d + 1）", g, p.GroupKey(), r.Groups())
			}
		}
	}
	m.recvInstr(ctx)
}

func parseExtPaging(m *Message, p *Paging) {
	p.Ext = m.bits(7, 4, 1)
	switch p.Ext {
	case ExtStop, ExtAll:
		if p.Ext == ExtStop {
			p.Stop = true
			m.add("拡張呼出サービス種別", "鳴動停止")
		} else {
			p.All = true
			m.add("拡張呼出サービス種別", "全 PS への呼出（一斉着信）")
		}
		if m.bits(1, 4, 1) != 0 || hexOctets(m.Octets[1:6]) != "00 00 00 00 00" || m.bits(7, 8, 5) != 0 {
			m.note("予約の欄が 0 でない（%s）", hexOctets(m.Octets[:7]))
		}
	case ExtBCD12:
		m.add("拡張呼出サービス種別", "BCD 12 桁以下の PS 番号（自営システムの番号計画）による呼出")
		p.Number = m.bcd(12, "PS 番号")
		m.add("PS 番号", "%s", p.Number)
	case ExtCS:
		m.add("拡張呼出サービス種別", "CS 内付加サービスでの着信")
		parseCSService(m, p)
	default:
		m.add("拡張呼出サービス種別", "予約（%s）", bin(p.Ext, 4))
		m.add("中身", "%s", hexOctets(m.Octets[:7]))
	}
}

func parseCSService(m *Message, p *Paging) {
	c := &CSService{}
	p.CS = c
	c.CallerIndex = m.bits(7, 6, 5)
	ext := m.bits(7, 7, 7) == 1
	if m.bits(7, 8, 8) != 0 {
		m.note("オクテット 7 のビット 8（予約）が 1")
	}
	if c.CallerIndex == 0 {
		c.MoreCaller = ext
		m.add("拡張情報識別", "%s", yesNo(ext, "発番号情報あり", "発番号情報なし"))
		m.add("CS 内付加サービス発番号", "基本着信種別")
		if m.bits(1, 4, 1) != 0 || m.bits(2, 8, 1) != 0 {
			m.note("オクテット 1 のビット 4〜1・オクテット 2（予約）が 0 でない")
		}
		for i := 0; i < 3; i++ {
			o := 3 + i
			ln := LineNotice{System: m.bits(o, 5, 4), Kind: m.bits(o, 3, 1)}
			c.Lines[i] = ln
			m.add(fmt.Sprintf("回線 %d", i+1), "%s %s", systemNotice[ln.System], lineKind[ln.Kind])
			if m.bits(o, 8, 6) != 0 {
				m.note("オクテット %d のビット 8〜6（予約）が 0 でない", o)
			}
		}
		c.OutsideBusy, c.InsideBusy = m.bits(6, 6, 6) == 1, m.bits(6, 5, 5) == 1
		m.add("状態通知", "外線 %s・内線 %s", yesNo(c.OutsideBusy, "BUSY", "NOT BUSY"), yesNo(c.InsideBusy, "BUSY", "NOT BUSY"))
		if m.bits(6, 8, 7) != 0 || m.bits(6, 4, 1) != 0 {
			m.note("オクテット 6 の予約の欄が 0 でない")
		}
		return
	}
	m.add("CS 内付加サービス発番号", "発番号 %d", c.CallerIndex)
	if !ext {
		m.note("発番号を運ぶのに拡張情報識別が 0（1 固定）")
	}
	c.Caller = m.bcd(11, "発番号")
	m.add("発番号", "%s", c.Caller)
}

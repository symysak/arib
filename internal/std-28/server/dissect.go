package server


import (
	"bytes"
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
	"github.com/symysak/arib/internal/std-28/l2"
	"github.com/symysak/arib/internal/std-28/l3"
)

type Node struct {
	D     int    `json:"d"`
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
	Desc  string `json:"desc,omitempty"`
	Dump  string `json:"dump,omitempty"`
	Off   int    `json:"off"`
	Len   int    `json:"len"`
}

type Dump struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Hex   string `json:"hex"`
	Bits  int    `json:"bits"`
}

type Dissection struct {
	Tree  []Node `json:"tree"`
	Dumps []Dump `json:"dumps"`
}

func bitsHex(b []uint8) string { return fmt.Sprintf("%X", l1.Bytes(b)) }

func bitStr(b []uint8) string {
	var sb bytes.Buffer
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte(' ')
		}
		sb.WriteByte('0' + v)
	}
	return sb.String()
}

func dissectL1(d *Dissection, s *l1.Slot, b *burstInfo) {
	if s == nil {
		return
	}
	d.Dumps = append(d.Dumps, Dump{Name: "l1", Label: "L1 スロット（デスクランブル後）", Hex: bitsHex(s.Bits), Bits: len(s.Bits)})
	crc := "CRC 外れ"
	if s.CRCOK {
		crc = "CRC OK"
	}
	head := fmt.Sprintf("%s・%s・%s", s.Dir, s.Channel, crc)
	if b != nil {
		head += fmt.Sprintf("（%s）・SN %.1f dB・ずれ %+.0f Hz", b.method, b.snr, b.cfo)
	}
	phys := "通信用物理スロット"
	if s.Phys == l1.PhysControl {
		phys = "制御用物理スロット"
		if s.Channel == l1.ChSync {
			phys = "同期バースト"
		}
	}
	d.Tree = append(d.Tree, Node{D: 0, Name: "L1 " + phys, Desc: head, Dump: "l1", Off: 0, Len: len(s.Bits)})
	f := func(name string, off, n int, desc string) {
		d.Tree = append(d.Tree, Node{D: 1, Name: name, Value: bitStr(s.Bits[off : off+n]), Desc: desc, Dump: "l1", Off: off, Len: n})
	}
	uw := l1.UWPos(s.Phys)
	uwLen := len(l1.UW(s.Phys, s.Dir))
	f("R", 0, 4, "ランプ")
	f("SS・PR", 4, uw-4, "スタートシンボル・プリアンブル")
	f("UW", uw, uwLen, fmt.Sprintf("%s・%s", phys, s.Dir))
	ci := uw + uwLen
	f("CI", ci, 4, s.Channel.String())
	d.Tree = append(d.Tree, Node{D: 1, Name: "スクランブル初期値", Value: fmt.Sprintf("0x%03X", s.Init), Desc: initDesc(s)})
	if s.Phys == l1.PhysControl {
		body := l1.CtlBody
		switch s.Channel {
		case l1.ChBCCH, l1.ChPCH, l1.ChUSCCH2:
			cs, _, _ := s.IDs()
			f("発識別符号 CS-ID", body, l1.CSIDBits, cs.Hex()+"・"+cs.String())
			f("I", body+l1.CSIDBits, l1.CtlCRC-body-l1.CSIDBits, "")
		case l1.ChSCCH, l1.ChUSCCH1, l1.ChSync:
			cs, ps, _ := s.IDs()
			f("CS-ID", body, l1.CSIDBits, cs.Hex()+"・"+cs.String())
			f("PS-ID", body+l1.CSIDBits, l1.PSIDBits, ps.String())
			f("I", body+l1.CSIDBits+l1.PSIDBits, l1.CtlCRC-body-l1.CSIDBits-l1.PSIDBits, "")
		default:
			f("中身", body, l1.CtlCRC-body, "")
		}
		f("CRC", l1.CtlCRC, 16, crc)
		return
	}
	if s.Channel != l1.ChUSPCH1 {
		f("SACCH", l1.TrSA, 16, fmt.Sprintf("スロット順序ビット %d", s.Bits[l1.TrSA]))
	}
	f("I", l1.TrI, l1.TrCRC-l1.TrI, s.Channel.String())
	f("CRC", l1.TrCRC, 16, crc)
}

func initDesc(s *l1.Slot) string {
	if s.Init == l1.ControlInit {
		return "制御用（オール 1）"
	}
	return "通信用 = 1 + CS-ID の下位 9 ビット（または子機間の呼出符号）"
}

func dissectL2(d *Dissection, f *l2.Frame, s *l1.Slot, dir l1.Dir) {
	if f == nil {
		return
	}
	cmd := "レスポンス"
	if f.Command(dir) {
		cmd = "コマンド"
	}
	if f.FACCH && s != nil && s.Channel == l1.ChFACCH {
		o := l1.OctetsLSB(s.I())
		d.Dumps = append(d.Dumps, Dump{Name: "l2", Label: "L2 FACCH（オクテット）", Hex: fmt.Sprintf("%X", o), Bits: 8 * len(o)})
		d.Tree = append(d.Tree, Node{D: 0, Name: "L2 LAPDC FACCH", Desc: f.String() + "・" + cmd, Dump: "l2", Off: 0, Len: 8 * len(o)})
		d.Tree = append(d.Tree,
			Node{D: 1, Name: "制御フィールド", Value: fmt.Sprintf("0x%02X", f.Control), Desc: f.Kind.String() + ctlDesc(f), Dump: "l2", Off: 0, Len: 8},
			Node{D: 1, Name: "情報結合", Value: b01(f.Last), Desc: map[bool]string{true: "最終フレーム又は分割していないフレーム", false: "続く"}[f.Last], Dump: "l2", Off: 8, Len: 8},
			Node{D: 1, Name: "残り情報長", Value: fmt.Sprint(f.Len), Desc: "最終フレームのレイヤ 3 のオクテット数", Dump: "l2", Off: 8, Len: 8},
			Node{D: 1, Name: "C/R・SAPI", Value: fmt.Sprintf("%s・%03b", b01(f.CR), f.SAPI), Desc: cmd + sapiDesc(f.SAPI), Dump: "l2", Off: 8, Len: 16},
		)
		if len(f.Info) > 0 {
			d.Tree = append(d.Tree, Node{D: 1, Name: "情報", Value: fmt.Sprintf("%X", f.Info), Desc: fmt.Sprintf("%d オクテット", len(f.Info)), Dump: "l2", Off: 24, Len: 8 * len(f.Info)})
		}
		return
	}
	d.Tree = append(d.Tree, Node{D: 0, Name: "L2 LAPDC SACCH", Desc: f.String() + "・" + cmd + "（2 スロットで 1 フレーム）"})
	d.Tree = append(d.Tree,
		Node{D: 1, Name: "制御フィールド", Value: fmt.Sprintf("0x%02X", f.Control), Desc: f.Kind.String() + ctlDesc(f)},
		Node{D: 1, Name: "情報結合", Value: b01(f.Last)},
		Node{D: 1, Name: "情報長", Value: fmt.Sprint(f.Len), Desc: "1 か 2 オクテット"},
		Node{D: 1, Name: "C/R・SAPI", Value: fmt.Sprintf("%s・%03b", b01(f.CR), f.SAPI), Desc: cmd + sapiDesc(f.SAPI)},
	)
	if len(f.Info) > 0 {
		d.Tree = append(d.Tree, Node{D: 1, Name: "情報", Value: fmt.Sprintf("%X", f.Info)})
	}
}

func b01(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func ctlDesc(f *l2.Frame) string {
	switch f.Kind {
	case l2.KindI:
		return fmt.Sprintf(" N(S)=%d N(R)=%d P=%s", f.NS, f.NR, b01(f.PF))
	case l2.KindRR, l2.KindRNR:
		return fmt.Sprintf(" N(R)=%d P/F=%s", f.NR, b01(f.PF))
	}
	return " P/F=" + b01(f.PF)
}

func sapiDesc(s int) string {
	if s == 1 {
		return "・接続制御"
	}
	return fmt.Sprintf("・SAPI %d（予約）", s)
}

func dissectL3(d *Dissection, m *l3.Message) {
	raw := m.Raw
	d.Dumps = append(d.Dumps, Dump{Name: "l3", Label: "L3 " + m.Proto, Hex: fmt.Sprintf("%X", raw), Bits: 8 * len(raw)})
	desc := m.Name
	if m.HasCall {
		desc += fmt.Sprintf("・呼番号 %d", m.CallRef)
	}
	d.Tree = append(d.Tree, Node{D: 0, Name: "L3 " + m.Proto + " " + m.Name, Desc: desc, Dump: "l3", Off: 0, Len: 8 * len(raw)})
	if len(raw) == 0 {
		return
	}
	d.Tree = append(d.Tree, Node{D: 1, Name: "プロトコル識別子", Value: fmt.Sprintf("0x%02X", raw[0]), Desc: pdDesc(raw[0]), Dump: "l3", Off: 0, Len: 8})
	pos := 1
	if m.Proto == "CC" && len(raw) > 1 {
		n := int(raw[1] & 0x0F)
		end := min(len(raw), 2+n)
		d.Tree = append(d.Tree, Node{D: 1, Name: "呼番号", Value: fmt.Sprintf("% X", raw[1:end]),
			Desc: fmt.Sprintf("長さ %d・値 %d・フラグ %s", n, m.CallRef, b01(m.CallFlag)), Dump: "l3", Off: 8, Len: 8 * (end - 1)})
		pos = end
	}
	if pos < len(raw) {
		d.Tree = append(d.Tree, Node{D: 1, Name: "メッセージ種別", Value: fmt.Sprintf("0x%02X", raw[pos]), Desc: m.Name, Dump: "l3", Off: 8 * pos, Len: 8})
		pos++
	}
	for _, ie := range m.IEs {
		off, n := -1, len(ie.Raw)
		if n > 0 {
			if i := bytes.Index(raw[pos:], ie.Raw); i >= 0 {
				off = pos + i
				pos = off + n
			}
		}
		node := Node{D: 1, Name: ie.Name, Value: fmt.Sprintf("% X", ie.Raw)}
		if off >= 0 {
			node.Dump, node.Off, node.Len = "l3", 8*off, 8*n
		}
		if len(ie.Fields) == 1 && ie.Fields[0].Name == ie.Name {
			node.Desc = ie.Fields[0].Value
			d.Tree = append(d.Tree, node)
			continue
		}
		d.Tree = append(d.Tree, node)
		for _, f := range ie.Fields {
			c := Node{D: 2, Name: f.Name, Value: f.Value}
			if off >= 0 {
				c.Dump, c.Off, c.Len = "l3", 8*off, 8*n
			}
			d.Tree = append(d.Tree, c)
		}
	}
	for _, n := range m.Notes {
		d.Tree = append(d.Tree, Node{D: 1, Name: "⚠ 規格の検査", Desc: n})
	}
}

func pdDesc(b byte) string {
	switch b {
	case l3.PDRT:
		return "無線区間無線管理（RT）"
	case l3.PDMM:
		return "無線区間移動管理（MM）"
	case l3.PDCC:
		return "無線区間呼制御（CC）"
	}
	return "予約・国内利用"
}

func dissectLCCH(d *Dissection, name string, fields []Field, notes []string, oct []byte, info []uint8) {
	if len(oct) == 0 && len(info) > 0 {
		oct = l1.OctetsLSB(info)
	}
	if len(oct) > 0 {
		d.Dumps = append(d.Dumps, Dump{Name: "lcch", Label: "LCCH の I（オクテット）", Hex: fmt.Sprintf("%X", oct), Bits: 8 * len(oct)})
	}
	d.Tree = append(d.Tree, Node{D: 0, Name: "LCCH " + name, Dump: "lcch", Off: 0, Len: 8 * len(oct)})
	for _, f := range fields {
		d.Tree = append(d.Tree, Node{D: 1, Name: f.Name, Value: f.Value})
	}
	for _, n := range notes {
		d.Tree = append(d.Tree, Node{D: 1, Name: "注", Desc: n})
	}
}

type burstInfo struct {
	method   string
	snr, cfo float64
}

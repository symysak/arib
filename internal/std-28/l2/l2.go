package l2

import (
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
)

type Kind int

const (
	KindUnknown Kind = iota
	KindI
	KindRR
	KindRNR
	KindSABM
	KindDISC
	KindUI
	KindUA
	KindDM
	KindFRMR
)

var kindNames = [...]string{"?", "I", "RR", "RNR", "SABM", "DISC", "UI", "UA", "DM", "FRMR"}

func (k Kind) String() string { return kindNames[k] }

type Frame struct {
	FACCH   bool
	Control byte
	Kind    Kind
	NS, NR  int
	PF      bool
	CR      bool
	SAPI    int
	Last    bool
	Len     int
	Info    []byte
}

func (f *Frame) Command(d l1.Dir) bool {
	if d == l1.Down {
		return f.CR
	}
	return !f.CR
}

func (f *Frame) String() string {
	s := f.Kind.String()
	switch f.Kind {
	case KindI:
		s += fmt.Sprintf(" N(S)=%d N(R)=%d", f.NS, f.NR)
	case KindRR, KindRNR:
		s += fmt.Sprintf(" N(R)=%d", f.NR)
	}
	if f.PF {
		s += " P/F"
	}
	if f.Kind == KindI || f.Kind == KindUI {
		if f.Last {
			s += fmt.Sprintf(" 最終 %d オクテット", f.Len)
		} else {
			s += " 続く"
		}
	}
	if f.SAPI != 1 {
		s += fmt.Sprintf(" SAPI=%d（予約）", f.SAPI)
	}
	return s
}

func decodeControl(f *Frame, c byte) {
	f.Control = c
	switch {
	case c&1 == 0:
		f.Kind = KindI
		f.NS = int(c>>1) & 7
		f.PF = c&0x10 != 0
		f.NR = int(c>>5) & 7
	case c&3 == 1:
		f.NR = int(c>>5) & 7
		f.PF = c&0x10 != 0
		switch c & 0x0F {
		case 0x01:
			f.Kind = KindRR
		case 0x05:
			f.Kind = KindRNR
		}
	default:
		f.PF = c&0x10 != 0
		switch c &^ 0x10 {
		case 0x2F:
			f.Kind = KindSABM
		case 0x43:
			f.Kind = KindDISC
		case 0x03:
			f.Kind = KindUI
		case 0x63:
			f.Kind = KindUA
		case 0x0F:
			f.Kind = KindDM
		case 0x87:
			f.Kind = KindFRMR
		}
	}
}

func ParseFACCH(bits []uint8) *Frame {
	o := l1.OctetsLSB(bits[:160])
	f := &Frame{FACCH: true}
	decodeControl(f, o[0])
	f.Last = o[1]&1 == 1
	f.Len = int(o[1]>>1) & 0x1F
	f.CR = o[1]&0x40 != 0
	f.SAPI = int(o[2]&3)<<1 | int(o[1]>>7)
	n := 17
	if f.Last && f.Len <= 17 {
		n = f.Len
	}
	if f.Kind == KindI || f.Kind == KindUI {
		f.Info = append([]byte(nil), o[3:3+n]...)
	}
	return f
}

func ParseSACCH(s1, s2 []uint8) *Frame {
	b := append(append([]uint8(nil), s1[1:16]...), s2[1:16]...)
	f := &Frame{}
	decodeControl(f, byte(l1.Value(rev(b[0:8]))))
	f.Last = b[8] == 1
	f.Len = 1 + int(b[9])
	f.CR = b[10] == 1
	f.SAPI = int(b[13])<<2 | int(b[12])<<1 | int(b[11])
	if f.Kind == KindI || f.Kind == KindUI {
		info := l1.OctetsLSB(b[14:30])
		n := 2
		if f.Last {
			n = f.Len
		}
		f.Info = info[:n]
	}
	return f
}

func rev(b []uint8) []uint8 {
	r := make([]uint8, len(b))
	for i := range b {
		r[len(b)-1-i] = b[i]
	}
	return r
}

func Control(k Kind, ns, nr int, pf bool) byte {
	var p byte
	if pf {
		p = 0x10
	}
	switch k {
	case KindI:
		return byte(nr&7)<<5 | p | byte(ns&7)<<1
	case KindRR:
		return byte(nr&7)<<5 | p | 0x01
	case KindRNR:
		return byte(nr&7)<<5 | p | 0x05
	case KindSABM:
		return 0x2F | p
	case KindDISC:
		return 0x43 | p
	case KindUI:
		return 0x03
	case KindUA:
		return 0x63 | p
	case KindDM:
		return 0x0F | p
	case KindFRMR:
		return 0x87 | p
	}
	return 0
}

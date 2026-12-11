package l1

import "fmt"

const (
	SymbolRate   = 192000
	SlotBits     = 240
	BurstBits    = 224
	BurstSymbols = BurstBits / 2
	SlotSymbols  = SlotBits / 2
	FrameSymbols = 8 * SlotSymbols
	FrameSec     = 0.005
)

const (
	CtlUW      = 68
	CtlUWLen   = 32
	CtlCI      = 100
	CtlBody    = 104
	CtlCRC     = 208
	CtlCRCFrom = CtlCI
	TrUW    = 12
	TrUWLen = 16
	TrCI    = 28
	TrSA    = 32
	TrI     = 48
	TrCRC   = 208
	CtlScr = CtlBody
	TrScr  = TrI
)

var (
	UWControlUp   = mustBits("01101011100010011001101011110000")
	UWControlDown = mustBits("01010000111011110010100110010011")
	UWTrafficUp   = mustBits("1110000101001001")
	UWTrafficDown = mustBits("0011110101001100")
)

func Preamble(n int) []uint8 {
	b := make([]uint8, n)
	pat := [4]uint8{1, 0, 0, 1}
	for i := range b {
		b[i] = pat[i%4]
	}
	return b
}

func mustBits(s string) []uint8 {
	b := make([]uint8, 0, len(s))
	for _, c := range s {
		switch c {
		case '0':
			b = append(b, 0)
		case '1':
			b = append(b, 1)
		case ' ':
		default:
			panic("bits: " + s)
		}
	}
	return b
}

func ParseBits(s string) []uint8 { return mustBits(s) }

type Dir int

const (
	Down Dir = iota
	Up
)

func (d Dir) String() string {
	if d == Up {
		return "上り"
	}
	return "下り"
}

type Phys int

const (
	PhysControl Phys = iota
	PhysTraffic
)

func UW(p Phys, d Dir) []uint8 {
	switch {
	case p == PhysControl && d == Up:
		return UWControlUp
	case p == PhysControl:
		return UWControlDown
	case d == Up:
		return UWTrafficUp
	}
	return UWTrafficDown
}

func UWPos(p Phys) int {
	if p == PhysControl {
		return CtlUW
	}
	return TrUW
}

type CI uint8

const (
	CIBCCHB  CI = 0b0011
	CIBCCHA  CI = 0b0100
	CISCCH   CI = 0b1010
	CIPCH    CI = 0b1011
	CIUSCCH1 CI = 0b1110
	CIUSCCH2 CI = 0b1111
)

const (
	CITCH    CI = 0b0000
	CIFACCH  CI = 0b0001
	CIUSPCH2 CI = 0b0010
	CIUSPCH1 CI = 0b0011
	CISync   CI = 0b1001
	CITCH2   CI = 0b1100
	CIVOX    CI = 0b1111
)

type Channel int

const (
	ChUnknown Channel = iota
	ChBCCH
	ChPCH
	ChSCCH
	ChUSCCH1
	ChUSCCH2
	ChSync
	ChUSPCH2
	ChTCH
	ChFACCH
	ChUSPCH1
	ChTCH2
	ChVOX
)

var chNames = [...]string{"?", "BCCH", "PCH", "SCCH", "USCCH(1)", "USCCH(2)", "同期バースト", "USPCH(2)", "TCH", "FACCH", "USPCH(1)", "TCH2", "VOX"}

func (c Channel) String() string {
	if int(c) < len(chNames) {
		return chNames[c]
	}
	return "?"
}

func (c Channel) Control() bool { return c >= ChBCCH && c <= ChUSCCH2 }

func ClassifyCI(p Phys, d Dir, ci CI) Channel {
	if p == PhysControl {
		switch ci {
		case CISync:
			return ChSync
		case CIUSPCH2:
			return ChUSPCH2
		case CISCCH:
			return ChSCCH
		case CIUSCCH1:
			return ChUSCCH1
		}
		if d == Down {
			switch ci {
			case CIBCCHA, CIBCCHB:
				return ChBCCH
			case CIPCH:
				return ChPCH
			case CIUSCCH2:
				return ChUSCCH2
			}
		}
		return ChUnknown
	}
	switch ci {
	case CITCH:
		return ChTCH
	case CIFACCH:
		return ChFACCH
	case CIUSPCH1:
		return ChUSPCH1
	case CITCH2:
		return ChTCH2
	case CIVOX:
		return ChVOX
	}
	return ChUnknown
}

type Slot struct {
	Phys    Phys
	Dir     Dir
	CI      CI
	Channel Channel
	Bits    []uint8
	CRCOK   bool
	Init    uint16
}

func (s *Slot) Field(from, n int) []uint8 { return s.Bits[from : from+n] }

func (s *Slot) ControlBody() []uint8 { return s.Bits[CtlBody:CtlCRC] }

func (s *Slot) SA() []uint8 { return s.Bits[TrSA:TrI] }

func (s *Slot) I() []uint8 { return s.Bits[TrI:TrCRC] }

const (
	CSIDBits = 42
	PSIDBits = 28
)

func (s *Slot) IDs() (cs CSID, ps PSID, hasPS bool) {
	b := s.ControlBody()
	switch s.Channel {
	case ChBCCH, ChPCH, ChUSCCH2:
		return CSID(Value(b[:CSIDBits])), 0, false
	case ChSCCH, ChUSCCH1, ChSync:
		if s.Dir == Down {
			return CSID(Value(b[:CSIDBits])), PSID(Value(b[CSIDBits : CSIDBits+PSIDBits])), true
		}
		return CSID(Value(b[:CSIDBits])), PSID(Value(b[CSIDBits : CSIDBits+PSIDBits])), true
	}
	return 0, 0, false
}

func (s *Slot) Info() []uint8 {
	b := s.ControlBody()
	switch s.Channel {
	case ChBCCH, ChPCH, ChUSCCH2:
		return b[CSIDBits:]
	}
	return b[CSIDBits+PSIDBits:]
}

func (s *Slot) String() string {
	ok := "NG"
	if s.CRCOK {
		ok = "OK"
	}
	return fmt.Sprintf("%s %s CI=%04b CRC %s", s.Dir, s.Channel, uint8(s.CI), ok)
}

func Decode(raw []uint8, p Phys, d Dir, init uint16) *Slot {
	b := append([]uint8(nil), raw[:BurstBits]...)
	scr, ci := CtlScr, CtlCI
	if p == PhysTraffic {
		scr, ci = TrScr, TrCI
	}
	NewPN(init).Apply(b[scr:])
	s := &Slot{Phys: p, Dir: d, Bits: b, Init: init}
	s.CI = CI(Value(b[ci : ci+4]))
	s.Channel = ClassifyCI(p, d, s.CI)
	s.CRCOK = CheckCRC16(b[ci:], BurstBits-16-ci)
	return s
}

func Build(p Phys, d Dir, ci CI, body []uint8, init uint16) []uint8 {
	b := make([]uint8, BurstBits)
	uw := UW(p, d)
	pos := UWPos(p)
	copy(b[4:pos], Preamble(pos-4))
	copy(b[pos:], uw)
	cip := pos + len(uw)
	copy(b[cip:], Bits(uint64(ci), 4))
	copy(b[cip+4:BurstBits-16], body)
	PutCRC16(b[cip:], BurstBits-16-cip)
	scr := CtlScr
	if p == PhysTraffic {
		scr = TrScr
	}
	NewPN(init).Apply(b[scr:])
	return b
}

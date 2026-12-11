package lcch

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)

type Field struct {
	Name, Value string
}

type Message struct {
	Channel l1.Channel
	Dir     l1.Dir
	Type    byte
	Name    string
	Fields  []Field
	Notes   []string
	Octets  []byte

	AbsSlot int

	Radio   *RadioInfo
	Assign  *LinkAssign
	Paged   []string
	Page    *Paging
	Sys     *SystemInfo
	Sys2    *System2
	Request *LinkReq
	Reject  int
	Instr   *RecvInstr
}

type Context struct {
	Public bool
	Radio  *RadioInfo
}

func (c *Context) public() bool { return c != nil && c.Public }

func (c *Context) radio() *RadioInfo {
	if c == nil {
		return nil
	}
	return c.Radio
}

type RadioInfo struct {
	Interval int
	NSub     int
	NSG      int
	NPCH     int
	NGroup   int
	NBS      int
	NP       int
	NPCode   int

	Sys2Method int

	OffsetSlot int
	N1Offset   int

	AbsSlot int

	HasSys, HasSys2, HasOption bool

	UplinkTiming int
	CarrierConf  int

	EvenOdd    int
	EvenOddUse int

	GlobalPattern int

	Carriers []int
	Raw      string
}

func (r *RadioInfo) Related() bool { return r != nil && r.CarrierConf == 2 }

type LinkAssign struct {
	Carrier int
	Slot    int
	PS      l1.PSID

	RelSlot int
	AbsSlot int
	LCHType int
	Notify  bool
	RT, MM  bool
	CC      int
}

func (a *LinkAssign) Hz() float64 { return l1.CarrierHz(a.Carrier) }

type LinkReq struct {
	Retry     bool
	LCHType   int
	LCHProto  int
	RT, MM    bool
	CC        int
	System    int
	Version   int
	Band      int
	Reason    int
	AreaState int
}

type SystemInfo struct {
	LCHType, LCHProto int
	RTOptional        bool
	MMOptional        bool
	CC                int
	CSInfo            int
	Unusable          bool
	Versions          int
	Area              int
	RegGroups         int
	RegGroupBits      int
	Restrict          int
	AccessPeriod      int
	State             int
	Use45             int
}

type System2 struct {
	Country     uint16
	CountryText string
	Systems     int
	Versions    int
	BPSK        bool
	MultiSlot   int
	State       int
	AreaMethods int
}

type RecvInstr struct {
	Local bool
	Pattern int
	Target int
	State  int
	Bits56 int
}

func Parse(ch l1.Channel, dir l1.Dir, info []uint8) *Message { return ParseCtx(ch, dir, info, nil) }

func ParseCtx(ch l1.Channel, dir l1.Dir, info []uint8, ctx *Context) *Message {
	m := &Message{Channel: ch, Dir: dir, Octets: l1.OctetsLSB(info), Reject: -1}
	parse(m, len(info), ctx)
	return m
}

func (m *Message) Text() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s %s", m.Channel, m.Name)
	for _, f := range m.Fields {
		fmt.Fprintf(&sb, " %s=%s", f.Name, f.Value)
	}
	for _, n := range m.Notes {
		sb.WriteString(" ⚠")
		sb.WriteString(n)
	}
	return sb.String()
}

func (m *Message) Field(name string) string {
	for _, f := range m.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

func (m *Message) add(name, format string, a ...any) {
	m.Fields = append(m.Fields, Field{name, fmt.Sprintf(format, a...)})
}

func (m *Message) note(format string, a ...any) { m.Notes = append(m.Notes, fmt.Sprintf(format, a...)) }

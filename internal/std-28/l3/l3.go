package l3

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)

const (
	PDRT = 0x43
	PDMM = 0x44
	PDCC = 0x45
)

type Field struct {
	Name, Value string
}

type IE struct {
	ID     int
	Name   string
	Fields []Field
	Raw    []byte
}

type Assign struct {
	Carrier int
	Slot    int
	What    string
}

type Message struct {
	PD    byte
	Proto string
	Type  byte
	Name  string
	CallRef  int
	CallFlag bool
	HasCall  bool
	IEs      []IE
	Notes []string
	Raw   []byte

	Assign   *Assign
	Key      *uint16
	Called   string
	Calling  string
	PSNumber string
	Release  bool
	Voice    *bool
}

func Parse(b []byte, dir l1.Dir) (*Message, error) {
	if len(b) < 2 {
		return nil, fmt.Errorf("短すぎる（%d オクテット）", len(b))
	}
	m := &Message{PD: b[0], Raw: append([]byte(nil), b...)}
	switch b[0] {
	case PDRT:
		m.Proto = "RT"
		parseRT(m, b, dir)
	case PDMM:
		m.Proto = "MM"
		parseMM(m, b, dir)
	case PDCC:
		m.Proto = "CC"
		parseCC(m, b, dir)
	default:
		m.Proto = "?"
		m.Name = fmt.Sprintf("プロトコル識別子 0x%02X（予約・国内利用）", b[0])
	}
	return m, nil
}

func (m *Message) Text() string {
	var sb strings.Builder
	sb.WriteString(m.Proto)
	sb.WriteString(" ")
	sb.WriteString(m.Name)
	if m.HasCall {
		fmt.Fprintf(&sb, " [呼番号 %d%s]", m.CallRef, map[bool]string{true: "*", false: ""}[m.CallFlag])
	}
	for _, ie := range m.IEs {
		for _, f := range ie.Fields {
			fmt.Fprintf(&sb, " %s=%s", f.Name, f.Value)
		}
	}
	for _, n := range m.Notes {
		sb.WriteString(" ⚠")
		sb.WriteString(n)
	}
	return sb.String()
}

func (m *Message) note(format string, a ...any) { m.Notes = append(m.Notes, fmt.Sprintf(format, a...)) }

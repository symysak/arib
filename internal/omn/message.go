package omn

import (
	"fmt"
	"time"
)

const (
	TypeIdle     = 0x11
	TypeHead1    = 0xD1
	TypeHead2    = 0xD2
	TypePoll     = 0x21
	TypeTime     = 0x2F
	TypeCallSet  = 0x52
	PollEntries  = 21
	TrainMissing = 13
)

type Message struct {
	Raw  [DataBytes]byte
	Type byte
	Pos int
	Train int
	Op    int
	OpRaw byte
	Flag  bool
	Time time.Time
}

func ParseMessage(d [DataBytes]byte) Message {
	m := Message{Raw: d, Type: d[0], Pos: -1}
	switch d[0] {
	case TypeHead1, TypeHead2, TypePoll, TypeTime:
		if p := int(d[1] >> 3); p < SuperFrames {
			m.Pos = p
		}
	}
	switch d[0] {
	case TypePoll:
		m.Train = int(d[2])
		m.OpRaw = d[3]
		m.Op = opNumber(d[3])
		m.Flag = d[11]&1 == 1
	case TypeTime:
		if t, ok := bcdTime(d[4:10]); ok {
			m.Time = t
		}
	}
	return m
}

func opNumber(v byte) int {
	hi, lo := int(v>>4), int(v&0xF)
	if hi == 0xA {
		hi = 0
	}
	if lo == 0xA {
		lo = 0
	}
	return hi*10 + lo
}

var JST = time.FixedZone("JST", 9*3600)

func bcdTime(b []byte) (time.Time, bool) {
	var v [6]int
	for i, x := range b {
		h, l := int(x>>4), int(x&0xF)
		if h > 9 || l > 9 {
			return time.Time{}, false
		}
		v[i] = h*10 + l
	}
	if v[1] < 1 || v[1] > 12 || v[2] < 1 || v[2] > 31 || v[3] > 23 || v[4] > 59 || v[5] > 59 {
		return time.Time{}, false
	}
	return time.Date(2000+v[0], time.Month(v[1]), v[2], v[3], v[4], v[5], 0, JST), true
}

func TypeName(t byte) string {
	switch t {
	case TypeIdle:
		return "待ち受け"
	case TypeHead1, TypeHead2:
		return "単位の頭"
	case TypePoll:
		return "ポーリング"
	case TypeTime:
		return "時刻"
	case TypeCallSet:
		return "呼の設定"
	}
	return fmt.Sprintf("%02X", t)
}

func (m Message) Hex() string {
	s := make([]byte, 0, 3*DataBytes)
	for i, x := range m.Raw {
		if i > 0 {
			s = append(s, ' ')
		}
		s = fmt.Appendf(s, "%02X", x)
	}
	return string(s)
}

func (m Message) Text() string {
	switch m.Type {
	case TypePoll:
		f := ""
		if m.Flag {
			f = " 旗"
		}
		return fmt.Sprintf("ポーリング 編成 %02d → 運用 %02d%s", m.Train, m.Op, f)
	case TypeTime:
		if !m.Time.IsZero() {
			return "時刻 " + m.Time.Format("2006-01-02 15:04:05")
		}
	case TypeCallSet:
		return "呼の設定 " + m.Hex()
	}
	return TypeName(m.Type)
}

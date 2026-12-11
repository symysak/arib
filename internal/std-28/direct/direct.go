package direct

import (
	"fmt"

	"github.com/symysak/arib/internal/std-28/l1"
)

type Message struct {
	Type    byte
	Name    string
	LCH     string
	Proto   string
	Info    string
	Version string
	FromNum int
	System  uint32
	ToNum   int
	From    l1.PSID
}

func Is(info []uint8) bool {
	o := l1.OctetsLSB(info)
	return len(o) > 0 && o[0]&0xF8 == 0x80 && o[0]&7 <= 6
}

var names = [...]string{"呼出", "応答", "同期", "第 1 呼出", "第 1 同期", "第 2 呼出", "第 2 同期"}

func Parse(s *l1.Slot) *Message {
	info := s.Info()
	o := l1.OctetsLSB(info)
	m := &Message{Type: o[0]}
	if k := int(o[0] & 7); o[0]&0xF8 == 0x80 && k < len(names) {
		m.Name = names[k]
	} else {
		m.Name = fmt.Sprintf("予約（%08b）", o[0])
	}
	m.LCH = map[byte]string{0: "標準（32kbit/s）", 1: "予約（16kbit/s）", 2: "予約（8kbit/s）", 3: "予約"}[o[1]>>5]
	if m.LCH == "" {
		m.LCH = "オプション"
	}
	m.Proto = [...]string{"標準", "予約", "オプション", "オプション"}[o[1]>>3&3]
	m.Info = [...]string{"音声", "非制限デジタル情報"}[o[1]>>2&1]
	m.Version = [...]string{"バージョン 0（第 1・2 版）", "バージョン 1（第 3 版・改訂 1）", "バージョン 2（第 3 版改訂 2）", "予約"}[o[1]&3]
	m.FromNum = int(o[2])<<5 | int(o[3]>>3)
	b := s.ControlBody()
	m.System = uint32(l1.Value(b[:29]))
	m.ToNum = int(l1.Value(b[29:42]))
	m.From = l1.PSID(l1.Value(b[42:70]))
	return m
}

func (m *Message) TrafficInit() uint16 { return 0x200 | uint16(m.System&0x1FF) }

func (m *Message) Text() string {
	return fmt.Sprintf("子機間直接通話 %s 発 PS-ID %s（呼出番号 %d）→ 着 呼出番号 %d・システム／グループ呼出符号 %d  %s %s %s %s",
		m.Name, m.From, m.FromNum, m.ToNum, m.System, m.LCH, m.Proto, m.Info, m.Version)
}

package callid8

import (
	"fmt"

	"github.com/symysak/arib/internal/std-t98/fsk4/l3"
)

const Name = "call-id8"

type layout struct{ units, dst, src int }

var layouts = map[int]layout{13: {4, 28, 36}, 28: {4, 28, 36}, 34: {2, 26, 18}}

func init() {
	for _, m := range []int{13, 28, 34} {
		l := layouts[m]
		l3.RegisterMaker(l3.MakerFormat{Maker: m, Format: Name, New: func() l3.MakerReader { return reader{l} }})
	}
}

type reader struct{ l layout }

func Dest(d int) (kind string, n int) {
	switch {
	case d == 0:
		return "全体", -1
	case d <= 200:
		return "個別", d
	}
	return "グループ", d - 200
}

func (r reader) SACCH(msg l3.Message) (l3.MakerInfo, bool) {
	if msg.Type != 0x02 || msg.Units != r.l.units {
		return l3.MakerInfo{}, false
	}
	b := msg.MakerDefBits()
	d, src := l3.BitsOf(b, r.l.dst, 8), l3.BitsOf(b, r.l.src, 8)
	kind, n := Dest(d)
	m := l3.MakerInfo{What: "選択呼出のヘッダ", Kind: kind, Src: src, Dst: n, Status: -1}
	m.Rows = []l3.Row{
		{Name: fmt.Sprintf("宛先（%d–%d）", r.l.dst, r.l.dst+7), Text: fmt.Sprintf("%d（0 = 全体・1〜200 = 個別・201〜255 = グループ − 200）", d)},
		{Name: fmt.Sprintf("送信元（%d–%d）", r.l.src, r.l.src+7), Text: fmt.Sprint(src)},
	}
	m.Summary = "選択呼出 " + m.CallText()
	return m, true
}

func (reader) NV2([10]byte, l3.MakerCtx) (l3.MakerInfo, bool) { return l3.MakerInfo{}, false }
func (reader) Plain([10]byte, l3.MakerCtx) bool               { return false }
func (reader) TxStart()                                       {}

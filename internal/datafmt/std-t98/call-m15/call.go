package callm15

import (
	"fmt"

	"github.com/symysak/arib/internal/std-t98/fsk4/l3"
)

const (
	Name  = "call-m15"
	Maker = 15
)

func init() {
	l3.RegisterMaker(l3.MakerFormat{Maker: Maker, Format: Name, New: func() l3.MakerReader { return reader{} }})
}

type reader struct{}

const formType = 0x02

func read(b []uint8, o int) (l3.MakerInfo, bool) {
	if l3.BitsOf(b, o, 8) != 1 {
		return l3.MakerInfo{}, false
	}
	src, dst, kind := l3.BitsOf(b, o+16, 16), l3.BitsOf(b, o+32, 16), l3.BitsOf(b, o+48, 3)
	k := "個別"
	switch {
	case dst == 0xFFFF:
		k = "全体"
	case kind == 1:
		k = "グループ"
	}
	m := l3.MakerInfo{What: "選択呼出のヘッダ", Kind: k, Src: src, Dst: dst, Status: -1}
	dstText := fmt.Sprintf("%d", dst)
	if dst == 0xFFFF {
		dstText = "0xFFFF（全体）"
	}
	m.Rows = []l3.Row{
		{Name: fmt.Sprintf("形の印（%d–%d）", o, o+7), Bits: bits(b, o, 8), Text: "1"},
		{Name: fmt.Sprintf("送信元（%d–%d）", o+16, o+31), Bits: bits(b, o+16, 16), Text: fmt.Sprintf("%d", src)},
		{Name: fmt.Sprintf("宛先（%d–%d）", o+32, o+47), Bits: bits(b, o+32, 16), Text: dstText},
		{Name: fmt.Sprintf("種類（%d–%d）", o+48, o+50), Bits: bits(b, o+48, 3), Text: fmt.Sprintf("%d（1 = グループ、ほか = 個別）", kind)},
	}
	m.Summary = "選択呼出 " + m.CallText()
	return m, true
}

func (reader) SACCH(msg l3.Message) (l3.MakerInfo, bool) {
	if msg.Maker != Maker || msg.Type != formType || msg.Units != 4 || len(msg.MakerDef) < 54 {
		return l3.MakerInfo{}, false
	}
	return read(msg.MakerDefBits(), 18)
}

func (reader) NV2(b [10]byte, ctx l3.MakerCtx) (l3.MakerInfo, bool) {
	if ctx.Maker != Maker {
		return l3.MakerInfo{}, false
	}
	bs := make([]uint8, 80)
	for i := range bs {
		bs[i] = uint8(l3.Bits(b[:], i, 1))
	}
	m, ok := read(bs, 0)
	if !ok {
		return m, false
	}
	m.What = "選択呼出のヘッダ（非音声 2）"
	return m, true
}

func (reader) Plain([10]byte, l3.MakerCtx) bool { return false }

func (reader) TxStart() {}

func bits(b []uint8, at, n int) string {
	out := make([]byte, n)
	for i := range out {
		out[i] = '0' + b[at+i]&1
	}
	return string(out)
}

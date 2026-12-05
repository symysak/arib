package omn

import (
	"github.com/symysak/arib/internal/rcr39qpsk/l1"
)

const (
	SlotBits = l1.SlotBits
	Slots = 4
	SuperFrames = 27
	ScrambleInit = 0x051
	TCHBits = 256
)

const (
	HeadPos  = 0
	SWPos    = 120
	CIPos    = 140
	CCPos    = 142
	SACCHPos = 148
	BIPos    = 312
)

const (
	SACCHIdle = 0x00ECB
	SACCHCall = 0x71661
)

const CICC = 0xC3

var scrRange = [][2]int{{8, 120}, {148, 320}}

var scrMask = func() (m [SlotBits]uint8) {
	n := 0
	for _, r := range scrRange {
		n += r[1] - r[0]
	}
	pn := l1.PN(ScrambleInit, n)
	k := 0
	for _, r := range scrRange {
		for i := r[0]; i < r[1]; i++ {
			m[i] = pn[k]
			k++
		}
	}
	return
}()

func ScrambleBits(b []uint8) {
	for i := range b {
		b[i] ^= scrMask[i]
	}
}

func DescrambleSoft(soft []float32) []float32 {
	out := make([]float32, len(soft))
	for i, v := range soft {
		if scrMask[i] == 1 {
			v = -v
		}
		out[i] = v
	}
	return out
}

func Hard(soft []float32) []uint8 { return l1.Hard(soft) }

type Kind int

const (
	KindNone  Kind = iota
	KindFACCH
	KindTCH
)

func (k Kind) String() string {
	switch k {
	case KindFACCH:
		return "FACCH"
	case KindTCH:
		return "TCH"
	}
	return "-"
}

type SW struct {
	Kind  Kind
	N     int
	Errs  int
	Super bool
}

func (s SW) Slot() int { return (s.N - 1) % 4 }

func FindSW(hard []uint8, maxErr int) SW {
	var w uint32
	for i := 0; i < 20; i++ {
		w = w<<1 | uint32(hard[SWPos+i]&1)
	}
	best := SW{Errs: 99}
	for i := 0; i < 8; i++ {
		p := l1.SW20[i]
		if e := popcount(w ^ p); e <= maxErr && e < best.Errs {
			best = SW{Kind: KindTCH, N: i + 1, Errs: e}
		}
		if e := popcount(w ^ p ^ 0xFFFFF); e <= maxErr && e < best.Errs {
			best = SW{Kind: KindFACCH, N: i + 1, Errs: e}
		}
	}
	if best.Kind == KindNone {
		return SW{}
	}
	best.Super = best.N > 4
	return best
}

func SWBits(kind Kind, slot int, super bool) uint32 {
	n := slot
	if super {
		n += 4
	}
	w := l1.SW20[n]
	if kind == KindFACCH {
		w ^= 0xFFFFF
	}
	return w
}

func popcount(x uint32) int {
	n := 0
	for ; x != 0; x &= x - 1 {
		n++
	}
	return n
}

func Field(b []uint8, pos, n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		v = v<<1 | uint32(b[pos+i]&1)
	}
	return v
}

func putField(b []uint8, pos, n int, v uint32) {
	for i := 0; i < n; i++ {
		b[pos+i] = uint8(v >> (n - 1 - i) & 1)
	}
}

func Fixed(b []uint8, kind Kind, slot int, super, call bool) {
	putField(b, 4, 4, 0x2)
	putField(b, SWPos, 20, SWBits(kind, slot, super))
	putField(b, CIPos, 8, CICC)
	sacch, bi := uint32(SACCHIdle), uint32(0)
	if call {
		sacch, bi = SACCHCall, 0xFF
	}
	putField(b, SACCHPos, 20, sacch)
	putField(b, BIPos, 8, bi)
}

type SlotInfo struct {
	SW    SW
	CICC  uint8
	SACCH uint32
	BI    uint8
}

func (s SlotInfo) Call() bool {
	return popcount(s.SACCH^SACCHCall) < popcount(s.SACCH^SACCHIdle)
}

func ReadSlot(desc []uint8) SlotInfo {
	return SlotInfo{
		SW:    FindSW(desc, 3),
		CICC:  uint8(Field(desc, CIPos, 8)),
		SACCH: Field(desc, SACCHPos, 20),
		BI:    uint8(Field(desc, BIPos, 8)),
	}
}

package scpcf107

import (
	"github.com/symysak/arib/internal/data"
	"github.com/symysak/arib/internal/std-t61/fec"
	"github.com/symysak/arib/internal/std-t61/l1"
)

const (
	TCHBits  = 256
	InfoBits = 107
	Patterns = 512
	Channel data.Channel = "T61-F107"
	Name                 = "f107"
	MaxCorrected = 6
)

const (
	SlotText = 0
	SlotOther = 1
)

type Form struct {
	Single, Pair, Text bool
}

func (f Form) Any() bool { return f.Single || f.Pair }

func FormOf(raw uint32) Form {
	s, fm := raw>>15&3, [2]uint32{raw >> 12 & 7, raw >> 9 & 7}
	var f Form
	if fm == [2]uint32{3, 3} {
		f.Single, f.Text = true, true
	}
	switch {
	case s == 0 && (fm == [2]uint32{3, 3} || fm == [2]uint32{5, 3} || fm == [2]uint32{3, 2}):
		f.Pair = true
	case s == 2 && (fm == [2]uint32{3, 2} || fm == [2]uint32{0, 2} || fm == [2]uint32{0, 5} || fm == [2]uint32{5, 2}):
		f.Single = true
	}
	return f
}

func Remask(tch []float32, init, wc int) []float32 {
	a, b := l1.ServiceTCHMask(init), l1.ServiceTCHMask(wc)
	out := make([]float32, len(tch))
	for i, v := range tch {
		if i < len(a) && a[i] != b[i] {
			v = -v
		}
		out[i] = v
	}
	return out
}

type Unit struct {
	OK        bool
	Info      []uint8
	Corrected int
	Pair      bool
}

func decode(code []float32) Unit {
	r := fec.BlockFACCH.Decode(code)
	return Unit{OK: r.CRCOK && r.Corrected <= MaxCorrected && !allZero(r.Info[:InfoBits]), Info: r.Info[:InfoBits], Corrected: r.Corrected}
}

func allZero(b []uint8) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

func DecodeSingle(tch []float32) Unit {
	if len(tch) != TCHBits {
		return Unit{}
	}
	return decode(tch)
}

func DecodePair(prev, cur []float32) Unit {
	if len(prev) != TCHBits || len(cur) != TCHBits {
		return Unit{}
	}
	code := make([]float32, 0, TCHBits)
	for i := 0; i < TCHBits; i += 2 {
		code = append(code, prev[i])
	}
	for i := 1; i < TCHBits; i += 2 {
		code = append(code, cur[i])
	}
	u := decode(code)
	u.Pair = true
	return u
}

func EncodeSingle(info []uint8) []uint8 { return fec.BlockFACCH.Encode(info[:InfoBits]) }

func DecodePICH(pi []float32, wc int) ([]uint8, bool) {
	if len(pi) != l1.SBPIEnd-l1.SBPIStr {
		return nil, false
	}
	pn := fec.PN95(wc, len(pi))
	x := make([]float32, len(pi))
	for i, v := range pi {
		if pn[i] == 1 {
			v = -v
		}
		x[i] = v
	}
	r := fec.BlockSyncBurst.Decode(x)
	return r.Info, r.CRCOK
}

func CallIDs(info []uint8) (grp, id int) {
	return int(fec.BitsToUint(info[6:16])), int(fec.BitsToUint(info[30:40]))
}

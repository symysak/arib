package l2

type Assembler struct {
	buf    []byte
	lastNS int
	haveNS bool
	busy   bool
	half []uint8
}

func (a *Assembler) Lost() { a.half = nil }

func (a *Assembler) SACCH(sa []uint8) *Frame {
	if sa[0] == 0 {
		a.half = append(a.half[:0], sa...)
		return nil
	}
	if a.half == nil {
		return nil
	}
	f := ParseSACCH(a.half, sa)
	a.half = nil
	return f
}

func (a *Assembler) Push(f *Frame) (msg []byte, dup bool) {
	switch f.Kind {
	case KindI:
		if a.haveNS && f.NS == a.lastNS {
			return nil, true
		}
		if a.haveNS && f.NS != (a.lastNS+1)&7 {
			a.buf, a.busy = nil, false
		}
		a.lastNS, a.haveNS = f.NS, true
	case KindUI:
	case KindSABM, KindDISC:
		a.haveNS = false
		a.buf, a.busy = nil, false
		return nil, false
	default:
		return nil, false
	}
	a.buf = append(a.buf, f.Info...)
	a.busy = true
	if !f.Last {
		return nil, false
	}
	out := a.buf
	a.buf, a.busy = nil, false
	return out, false
}

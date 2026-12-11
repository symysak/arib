package l1

type PN struct{ r uint16 }

const ControlInit = 0x3FF

func TrafficInit(cs CSID) uint16 { return 0x200 | uint16(cs.Raw()&0x1FF) }

func NewPN(init uint16) *PN { return &PN{r: init & 0x3FF} }

func (p *PN) Next() uint8 {
	out := uint8(p.r & 1)
	fb := (p.r ^ p.r>>7) & 1
	p.r = p.r>>1 | fb<<9
	return out
}

func (p *PN) Apply(bits []uint8) {
	for i := range bits {
		bits[i] ^= p.Next()
	}
}

type Privacy struct{ r uint16 }

func NewPrivacy(key uint16) *Privacy { return &Privacy{r: key} }

func (p *Privacy) Next() uint8 {
	r := p.r
	out := uint8(r & 1)
	fb := (r ^ r>>4 ^ r>>13 ^ r>>15) & 1
	p.r = r>>1 | fb<<15
	return out
}

func (p *Privacy) Apply(bits []uint8) {
	for i := range bits {
		bits[i] ^= p.Next()
	}
}

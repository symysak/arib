package l1

import "fmt"

type CSID uint64

func (c CSID) Raw() uint64 { return uint64(c) & (1<<42 - 1) }

func (c CSID) Public() bool { return c.Raw()>>41&1 == 1 }

func (c CSID) SystemCode() uint32 { return uint32(c.Raw() >> 13) }

func (c CSID) AdditionalID() uint16 { return uint16(c.Raw() & 0x1FFF) }

func (c CSID) Operator() uint16 { return uint16(c.Raw() >> 33) }

func (c CSID) PublicAdditional() uint64 { return c.Raw() & (1<<33 - 1) }

func (c CSID) PagingArea(np int) uint64 {
	if np <= 0 {
		return 0
	}
	if c.Public() {
		if np > 33 {
			np = 33
		}
		return c.PublicAdditional() >> (33 - np)
	}
	if np > 13 {
		np = 13
	}
	return uint64(c.AdditionalID()) >> (13 - np)
}

func (c CSID) String() string {
	if c.Public() {
		return fmt.Sprintf("公衆 事業者 %d 付加 %d", c.Operator(), c.PublicAdditional())
	}
	return fmt.Sprintf("自営 システム呼出符号 %d 付加 ID %d", c.SystemCode(), c.AdditionalID())
}

func (c CSID) Hex() string { return fmt.Sprintf("%011X", c.Raw()) }

type PSID uint32

func (p PSID) Raw() uint32 { return uint32(p) & (1<<28 - 1) }

func (p PSID) String() string { return fmt.Sprintf("%07X", p.Raw()) }

func Bits(v uint64, n int) []uint8 {
	b := make([]uint8, n)
	for i := 0; i < n; i++ {
		b[i] = uint8(v >> (n - 1 - i) & 1)
	}
	return b
}

func Value(b []uint8) uint64 {
	var v uint64
	for _, x := range b {
		v = v<<1 | uint64(x&1)
	}
	return v
}

func Bytes(b []uint8) []byte {
	out := make([]byte, (len(b)+7)/8)
	for i, x := range b {
		out[i/8] |= (x & 1) << (7 - i%8)
	}
	return out
}

func FromBytes(p []byte, n int) []uint8 {
	b := make([]uint8, n)
	for i := 0; i < n && i/8 < len(p); i++ {
		b[i] = p[i/8] >> (7 - i%8) & 1
	}
	return b
}

func OctetsLSB(b []uint8) []byte {
	out := make([]byte, (len(b)+7)/8)
	for i, x := range b {
		out[i/8] |= (x & 1) << (i % 8)
	}
	return out
}

func BitsLSB(p []byte, n int) []uint8 {
	b := make([]uint8, n)
	for i := 0; i < n && i/8 < len(p); i++ {
		b[i] = p[i/8] >> (i % 8) & 1
	}
	return b
}

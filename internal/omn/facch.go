package omn

import (
	"github.com/symysak/arib/internal/rcr39qpsk/l1"
)


const (
	facchInfo = 128
	facchMsg  = 107
	DataBytes = 12
)

var tchPos = func() (p [TCHBits]int) {
	k := 0
	for i := 8; i < 120; i++ {
		p[k] = i
		k++
	}
	for i := 168; i < 312; i++ {
		p[k] = i
		k++
	}
	return
}()

var facchOrder = func() (o [TCHBits]int) {
	for t := 0; t < TCHBits; t++ {
		o[16*(t%16)+t/16] = tchPos[t]
	}
	return
}()

type FACCH struct {
	W    uint8
	Data [DataBytes]byte
	N    uint8
	OK   bool
	Errs int
}

func DecodeFACCH(desc []float32) FACCH {
	code := make([]float32, TCHBits)
	for n, j := range facchOrder {
		code[n] = desc[j]
	}
	var f FACCH
	info, _ := l1.Viterbi(code)
	f.OK = crcOK(info)
	if !f.OK {
		for k, p := range listViterbi(code, facchKnown[:]) {
			if crcOK(p) && (k == 0 || knownType(byte(bitsVal(p[8:16])))) {
				info, f.OK = p, true
				break
			}
		}
	}
	f.W = uint8(bitsVal(info[0:8]))
	for i := 0; i < DataBytes; i++ {
		f.Data[i] = byte(bitsVal(info[8+8*i : 16+8*i]))
	}
	f.N = uint8(bitsVal(info[104:107]))
	re := l1.Encode(info)
	for i, v := range re {
		if (code[i] < 0) != (v == 1) && code[i] != 0 {
			f.Errs++
		}
	}
	return f
}

func EncodeFACCH(b []uint8, data [DataBytes]byte) {
	info := make([]uint8, 0, facchInfo)
	info = appendBits(info, 0xFF, 8)
	for _, x := range data {
		info = appendBits(info, uint32(x), 8)
	}
	info = appendBits(info, 0, 3)
	info = appendBits(info, uint32(l1.CRC16(info)), 16)
	info = appendBits(info, 0, 5)
	code := l1.Encode(info)
	for n, j := range facchOrder {
		b[j] = code[n]
	}
}

func VoiceBits(desc []uint8) []uint8 {
	out := make([]uint8, TCHBits)
	for j := 0; j < TCHBits/2; j++ {
		out[2*j] = desc[tchPos[j]]
		out[2*j+1] = desc[tchPos[TCHBits/2+j]]
	}
	return out
}

func VoiceSoft(desc []float32) []float32 {
	out := make([]float32, TCHBits)
	for j := 0; j < TCHBits/2; j++ {
		out[2*j] = desc[tchPos[j]]
		out[2*j+1] = desc[tchPos[TCHBits/2+j]]
	}
	return out
}

func PutVoice(b []uint8, pair []uint8) {
	for j := 0; j < TCHBits/2; j++ {
		b[tchPos[j]] = pair[2*j]
		b[tchPos[TCHBits/2+j]] = pair[2*j+1]
	}
}

func bitsVal(b []uint8) int {
	v := 0
	for _, x := range b {
		v = v<<1 | int(x&1)
	}
	return v
}

func appendBits(b []uint8, v uint32, n int) []uint8 {
	for i := n - 1; i >= 0; i-- {
		b = append(b, uint8(v>>i&1))
	}
	return b
}

func knownType(t byte) bool {
	switch t {
	case TypeIdle, TypeHead1, TypeHead2, TypePoll, TypeTime, TypeCallSet:
		return true
	}
	return false
}

func crcOK(info []uint8) bool {
	return l1.CRC16(info[:facchMsg]) == uint16(bitsVal(info[facchMsg:facchMsg+16]))
}

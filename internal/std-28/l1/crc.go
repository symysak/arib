package l1

func CRC16(bits []uint8) uint16 {
	reg := uint16(0xFFFF)
	for _, b := range bits {
		fb := (reg >> 15) ^ uint16(b&1)
		reg <<= 1
		if fb&1 == 1 {
			reg ^= 0x1021
		}
	}
	return reg
}

func PutCRC16(bits []uint8, n int) {
	c := CRC16(bits[:n])
	for i := 0; i < 16; i++ {
		bits[n+i] = uint8(c >> (15 - i) & 1)
	}
}

func CheckCRC16(bits []uint8, n int) bool {
	c := CRC16(bits[:n])
	for i := 0; i < 16; i++ {
		if bits[n+i]&1 != uint8(c>>(15-i)&1) {
			return false
		}
	}
	return true
}

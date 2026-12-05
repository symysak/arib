package ambe

const SoftFixMaxDist = 6

func SoftFix3600(soft [Bits3600]float32) (out [Bits3600]uint8, c0, c1 int) {
	var s FR32
	for k := 0; k < 36; k++ {
		s[rW[k]][rX[k]] = soft[2*k]
		s[rY[k]][rZ[k]] = soft[2*k+1]
	}
	var fr FR
	for i := range fr {
		for j := range fr[i] {
			if s[i][j] < 0 {
				fr[i][j] = 1
			}
		}
	}
	best, bm := 0, float32(-1e30)
	for info := 0; info < 4096; info++ {
		cw := &golay24Words[info]
		var m float32
		for j := 0; j < 24; j++ {
			if cw[j] == 0 {
				m += s[0][j]
			} else {
				m -= s[0][j]
			}
		}
		if m > bm {
			best, bm = info, m
		}
	}
	for j := 0; j < 24; j++ {
		if fr[0][j] != golay24Words[best][j] {
			c0++
		}
		fr[0][j] = golay24Words[best][j]
	}
	m := prng(&fr)
	var s1 [23]float32
	for j := 0; j < 23; j++ {
		s1[j] = s[1][j]
		if m[j] != 0 {
			s1[j] = -s1[j]
		}
	}
	best, bm = 0, float32(-1e30)
	for info := 0; info < 4096; info++ {
		cw := &golay23Words[info]
		var v float32
		for j := 0; j < 23; j++ {
			if cw[j] == 0 {
				v += s1[j]
			} else {
				v -= s1[j]
			}
		}
		if v > bm {
			best, bm = info, v
		}
	}
	for j := 0; j < 23; j++ {
		h := uint8(0)
		if s1[j] < 0 {
			h = 1
		}
		if h != golay23Words[best][j] {
			c1++
		}
		fr[1][j] = golay23Words[best][j] ^ m[j]
	}
	return FromFR(fr), c0, c1
}

type FR32 [4][24]float32

var golay23Words, golay24Words = func() (w23 [4096][23]uint8, w24 [4096][24]uint8) {
	for info := range w23 {
		w23[info] = golay23Encode(uint16(info))
		var p uint8
		for j := 0; j < 23; j++ {
			w24[info][j+1] = w23[info][j]
			p ^= w23[info][j]
		}
		w24[info][0] = p
	}
	return
}()

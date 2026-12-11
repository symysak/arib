package g726

import "fmt"

const SampleRate = 8000

type rate struct {
	bits  int
	qtab  []int
	dqln  []int
	wi    []int
	fi    []int
	zero  bool
	bleak uint
}

var rates = map[int]*rate{
	2: {
		bits: 2,
		qtab: []int{261},
		dqln: []int{116, 365, 365, 116},
		wi:   []int{-704, 14048, 14048, -704},
		fi:   []int{0, 0xE00, 0xE00, 0},
		zero: true, bleak: 8,
	},
	3: {
		bits:  3,
		qtab:  []int{8, 218, 331},
		dqln:  []int{-2048, 135, 273, 373, 373, 273, 135, -2048},
		wi:    []int{-128, 960, 4384, 18624, 18624, 4384, 960, -128},
		fi:    []int{0, 0x200, 0x400, 0xE00, 0xE00, 0x400, 0x200, 0},
		bleak: 8,
	},
	4: {
		bits: 4,
		qtab: []int{-124, 80, 178, 246, 300, 349, 400},
		dqln: []int{-2048, 4, 135, 213, 273, 323, 373, 425, 425, 373, 323, 273, 213, 135, 4, -2048},
		wi:    []int{-384, 576, 1312, 2048, 3584, 6336, 11360, 35904, 35904, 11360, 6336, 3584, 2048, 1312, 576, -384},
		fi:    []int{0, 0, 0, 0x200, 0x200, 0x200, 0x600, 0xE00, 0xE00, 0x600, 0x200, 0x200, 0x200, 0, 0, 0},
		bleak: 8,
	},
	5: {
		bits: 5,
		qtab: []int{-122, -16, 68, 139, 198, 250, 298, 339, 378, 413, 445, 475, 502, 528, 553},
		dqln: []int{-2048, -66, 28, 104, 169, 224, 274, 318, 358, 395, 429, 459, 488, 514, 539, 566,
			566, 539, 514, 488, 459, 429, 395, 358, 318, 274, 224, 169, 104, 28, -66, -2048},
		wi: []int{448, 448, 768, 1248, 1280, 1312, 1856, 3200, 4512, 5728, 7008, 8960, 11456, 14080, 16928, 22272,
			22272, 16928, 14080, 11456, 8960, 7008, 5728, 4512, 3200, 1856, 1312, 1280, 1248, 768, 448, 448},
		fi: []int{0, 0, 0, 0, 0, 0x200, 0x200, 0x200, 0x200, 0x200, 0x400, 0x600, 0x800, 0xA00, 0xC00, 0xC00,
			0xC00, 0xC00, 0xA00, 0x800, 0x600, 0x400, 0x200, 0x200, 0x200, 0x200, 0x200, 0, 0, 0, 0, 0},
		bleak: 9,
	},
}

func lookup(bitsPerCode int) *rate {
	r, ok := rates[bitsPerCode]
	if !ok {
		panic(fmt.Sprintf("g726: 符号語のビット数 %d は無い（2〜5）", bitsPerCode))
	}
	return r
}

type State struct {
	YL  int32
	YU  int16
	DMS int16
	DML int16
	AP  int16
	A   [2]int16
	B   [6]int16
	PK  [2]int16
	DQ  [6]int16
	SR  [2]int16
	TD  bool
}

func (s *State) Reset() {
	*s = State{YL: 34816, YU: 544}
	s.SR = [2]int16{32, 32}
	s.DQ = [6]int16{32, 32, 32, 32, 32, 32}
}

var power2 = [15]int{1, 2, 4, 8, 0x10, 0x20, 0x40, 0x80, 0x100, 0x200, 0x400, 0x800, 0x1000, 0x2000, 0x4000}

func quan(val int, table []int) int {
	i := 0
	for ; i < len(table); i++ {
		if val < table[i] {
			break
		}
	}
	return i
}

func fmult(an, srn int) int {
	var anmag int
	if an > 0 {
		anmag = an
	} else {
		anmag = (-an) & 0x1FFF
	}
	anexp := quan(anmag, power2[:]) - 6
	var anmant int
	switch {
	case anmag == 0:
		anmant = 32
	case anexp >= 0:
		anmant = anmag >> uint(anexp)
	default:
		anmant = anmag << uint(-anexp)
	}
	wanexp := anexp + ((srn >> 6) & 0xF) - 13
	wanmant := (anmant*(srn&0o77) + 0x30) >> 4
	var retval int
	if wanexp >= 0 {
		retval = (wanmant << uint(wanexp)) & 0x7FFF
	} else {
		retval = wanmant >> uint(-wanexp)
	}
	if (an ^ srn) < 0 {
		return -retval
	}
	return retval
}

func (s *State) predictorZero() int {
	sezi := 0
	for i := 0; i < 6; i++ {
		sezi += fmult(int(s.B[i])>>2, int(s.DQ[i]))
	}
	return sezi
}

func (s *State) predictorPole() int {
	return fmult(int(s.A[1])>>2, int(s.SR[1])) + fmult(int(s.A[0])>>2, int(s.SR[0]))
}

func (s *State) stepSize() int {
	if s.AP >= 256 {
		return int(s.YU)
	}
	y := int(s.YL >> 6)
	dif := int(s.YU) - y
	al := int(s.AP) >> 2
	if dif > 0 {
		y += (dif * al) >> 6
	} else if dif < 0 {
		y += (dif*al + 0x3F) >> 6
	}
	return y
}

func quantize(d, y int, r *rate) int {
	dqm := d
	if dqm < 0 {
		dqm = -dqm
	}
	exp := quan(dqm>>1, power2[:])
	mant := ((dqm << 7) >> uint(exp)) & 0x7F
	dl := (exp << 7) + mant
	dln := dl - (y >> 2)
	size := len(r.qtab)
	i := quan(dln, r.qtab)
	switch {
	case d < 0:
		return (size << 1) + 1 - i
	case i == 0 && !r.zero:
		return (size << 1) + 1
	default:
		return i
	}
}

func reconstruct(sign bool, dqln, y int) int {
	dql := dqln + (y >> 2)
	if dql < 0 {
		if sign {
			return -0x8000
		}
		return 0
	}
	dex := (dql >> 7) & 15
	dqt := 128 + (dql & 127)
	dq := int(int16((dqt << 7) >> uint(14-dex)))
	if sign {
		return dq - 0x8000
	}
	return dq
}

func toFloat(mag int, neg bool) int16 {
	exp := quan(mag, power2[:])
	v := (exp << 6) + ((mag << 6) >> uint(exp))
	if neg {
		v -= 0x400
	}
	return int16(v)
}

func (s *State) update(r *rate, y, wi, fi, dq, sr, dqsez int) {
	pk0 := int16(0)
	if dqsez < 0 {
		pk0 = 1
	}
	mag := dq & 0x7FFF

	ylint := int(s.YL >> 15)
	ylfrac := int(s.YL>>10) & 0x1F
	thr1 := (32 + ylfrac) << uint(ylint)
	thr2 := thr1
	if ylint > 9 {
		thr2 = 31 << 10
	}
	dqthr := (thr2 + (thr2 >> 1)) >> 1
	tr := s.TD && mag > dqthr

	yu := int(int16(y + ((wi - y) >> 5)))
	if yu < 544 {
		yu = 544
	} else if yu > 5120 {
		yu = 5120
	}
	s.YU = int16(yu)
	s.YL += int32(yu) + ((-s.YL) >> 6)

	var a2p int
	if tr {
		s.A = [2]int16{}
		s.B = [6]int16{}
	} else {
		pks1 := pk0 ^ s.PK[0]
		a2p = int(s.A[1]) - (int(s.A[1]) >> 7)
		if dqsez != 0 {
			fa1 := int(s.A[0])
			if pks1 == 0 {
				fa1 = -fa1
			}
			if fa1 < -8191 {
				a2p -= 0x100
			} else if fa1 > 8191 {
				a2p += 0xFF
			} else {
				a2p += fa1 >> 5
			}
			if pk0^s.PK[1] != 0 {
				if a2p <= -12160 {
					a2p = -12288
				} else if a2p >= 12416 {
					a2p = 12288
				} else {
					a2p -= 0x80
				}
			} else if a2p <= -12416 {
				a2p = -12288
			} else if a2p >= 12160 {
				a2p = 12288
			} else {
				a2p += 0x80
			}
		}
		a2p = int(int16(a2p))
		s.A[1] = int16(a2p)

		a1 := int(s.A[0])
		a1 -= a1 >> 8
		if dqsez != 0 {
			if pks1 == 0 {
				a1 += 192
			} else {
				a1 -= 192
			}
		}
		a1ul := int(int16(15360 - a2p))
		if a1 < -a1ul {
			a1 = -a1ul
		} else if a1 > a1ul {
			a1 = a1ul
		}
		s.A[0] = int16(a1)

		for i := 0; i < 6; i++ {
			b := int(s.B[i])
			b -= b >> r.bleak
			if dq&0x7FFF != 0 {
				if (dq ^ int(s.DQ[i])) >= 0 {
					b += 128
				} else {
					b -= 128
				}
			}
			s.B[i] = int16(b)
		}
	}

	copy(s.DQ[1:], s.DQ[:5])
	if mag == 0 {
		if dq >= 0 {
			s.DQ[0] = 0x20
		} else {
			s.DQ[0] = -992
		}
	} else {
		s.DQ[0] = toFloat(mag, dq < 0)
	}

	s.SR[1] = s.SR[0]
	switch {
	case sr == 0:
		s.SR[0] = 0x20
	case sr > 0:
		s.SR[0] = toFloat(sr, false)
	case sr > -32768:
		s.SR[0] = toFloat(int(int16(-sr)), true)
	default:
		s.SR[0] = -992
	}

	s.PK[1] = s.PK[0]
	s.PK[0] = pk0

	s.TD = !tr && a2p < -11776

	s.DMS = int16(int(s.DMS) + ((fi - int(s.DMS)) >> 5))
	s.DML = int16(int(s.DML) + (((fi << 2) - int(s.DML)) >> 7))
	ap := int(s.AP)
	diff := (int(s.DMS) << 2) - int(s.DML)
	if diff < 0 {
		diff = -diff
	}
	switch {
	case tr:
		ap = 256
	case y < 1536, s.TD, diff >= int(s.DML)>>3:
		ap += (0x200 - ap) >> 4
	default:
		ap += (-ap) >> 4
	}
	s.AP = int16(ap)
}

func (s *State) step(r *rate, code, y, se, sez int) int {
	dq := int(int16(reconstruct(code&(1<<uint(r.bits-1)) != 0, r.dqln[code], y)))
	var sr int
	if dq < 0 {
		sr = int(int16(se - (dq & 0x3FFF)))
	} else {
		sr = int(int16(se + dq))
	}
	dqsez := int(int16(sr - se + sez))
	s.update(r, y, r.wi[code], r.fi[code], dq, sr, dqsez)
	return sr
}

func (s *State) predict() (se, sez int) {
	sezi := int(int16(s.predictorZero()))
	sez = sezi >> 1
	sei := int(int16(sezi + s.predictorPole()))
	return sei >> 1, sez
}

func toPCM(sr int) int16 {
	v := sr << 2
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

func unpack(bits []uint8, n int) []uint8 {
	out := make([]uint8, len(bits)/n)
	for k := range out {
		var c uint8
		for j := 0; j < n; j++ {
			c = c<<1 | bits[k*n+j]&1
		}
		out[k] = c
	}
	return out
}

type Decoder struct {
	State
	r *rate
}

func NewDecoder(bitsPerCode int) *Decoder {
	d := &Decoder{r: lookup(bitsPerCode)}
	d.Reset()
	return d
}

func (d *Decoder) BitsPerCode() int { return d.r.bits }

func (d *Decoder) Decode(code uint8) int16 {
	c := int(code) & (1<<uint(d.r.bits) - 1)
	se, sez := d.predict()
	y := d.stepSize()
	return toPCM(d.step(d.r, c, y, se, sez))
}

func (d *Decoder) DecodeSlot(bits []uint8) []int16 {
	codes := unpack(bits, d.r.bits)
	out := make([]int16, len(codes))
	for i, c := range codes {
		out[i] = d.Decode(c)
	}
	return out
}

type Encoder struct {
	State
	r    *rate
	last int16
}

func NewEncoder(bitsPerCode int) *Encoder {
	e := &Encoder{r: lookup(bitsPerCode)}
	e.Reset()
	return e
}

func (e *Encoder) Reset() {
	e.State.Reset()
	e.last = 0
}

func (e *Encoder) BitsPerCode() int { return e.r.bits }

func (e *Encoder) Encode(pcm int16) uint8 {
	sl := int(pcm) >> 2
	se, sez := e.predict()
	d := int(int16(sl - se))
	y := e.stepSize()
	code := quantize(d, y, e.r)
	e.last = toPCM(e.step(e.r, code, y, se, sez))
	return uint8(code)
}

func (e *Encoder) Reconstructed() int16 { return e.last }

func (e *Encoder) EncodeSlot(pcm []int16) []uint8 {
	n := e.r.bits
	out := make([]uint8, 0, len(pcm)*n)
	for _, v := range pcm {
		c := e.Encode(v)
		for j := n - 1; j >= 0; j-- {
			out = append(out, (c>>uint(j))&1)
		}
	}
	return out
}

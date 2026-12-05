package synth

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"time"

	"github.com/symysak/arib/internal/omn"
	"github.com/symysak/arib/internal/omn/dsp"
	rdsp "github.com/symysak/arib/internal/rcr39qpsk/dsp"
)

type Slot struct {
	Kind  omn.Kind
	Data  [omn.DataBytes]byte
	Voice []uint8
	Call  bool
}

type Frame [omn.Slots]Slot

func Bits(s Slot, slot int, super bool) []uint8 {
	b := make([]uint8, omn.SlotBits)
	omn.Fixed(b, s.Kind, slot, super, s.Call)
	switch s.Kind {
	case omn.KindFACCH:
		omn.EncodeFACCH(b, s.Data)
	case omn.KindTCH:
		if s.Voice != nil {
			omn.PutVoice(b, s.Voice)
		}
	}
	omn.ScrambleBits(b)
	return b
}

type Options struct {
	SFStart  int
	OffsetHz float64
	CFOHz    float64
	SNRdB    float64
	G2       float64
	Seed     uint64
	Amp      float64
}

func IQ(frames []Frame, o Options) []complex64 {
	sym := make([]complex128, 0, len(frames)*omn.Slots*dsp.SlotSymbols)
	for i, f := range frames {
		super := (o.SFStart+i)%omn.SuperFrames == 0
		for s := 0; s < omn.Slots; s++ {
			sym = append(sym, dsp.Modulate(Bits(f[s], s, super))...)
		}
	}
	rng := rand.New(rand.NewPCG(o.Seed, 7))
	g2 := cmplx.Rect(o.G2, rng.Float64()*2*math.Pi)
	const sps = int(dsp.Fs / dsp.SymbolRate)
	h := rdsp.RootRaisedCosine(sps, 0.5, 6)
	out := make([]complex128, len(sym)*sps+len(h))
	for k := 0; k+1 < len(sym); k += 2 {
		a0, a1 := sym[k], sym[k+1]
		r := [2]complex128{a0 + g2*(-cmplx.Conj(a1)), a1 + g2*cmplx.Conj(a0)}
		for j := 0; j < 2; j++ {
			base := (k + j) * sps
			for i, v := range h {
				out[base+i] += r[j] * complex(v, 0)
			}
		}
	}
	amp := o.Amp
	if amp == 0 {
		amp = 0.3
	}
	f := o.OffsetHz + o.CFOHz
	ph := rng.Float64() * 2 * math.Pi
	var sigma float64
	if o.SNRdB != 0 {
		sigma = math.Sqrt(0.25 / math.Pow(10, o.SNRdB/10))
	}
	res := make([]complex64, len(out))
	for i, v := range out {
		v *= cmplx.Rect(amp, ph+2*math.Pi*f*float64(i)/dsp.Fs)
		if sigma > 0 {
			v += complex(rng.NormFloat64(), rng.NormFloat64()) * complex(sigma*amp, 0)
		}
		res[i] = complex64(v)
	}
	return res
}

type Net struct {
	Ops   map[int]int
	Flags map[int]bool
	T0    time.Time
}

var pollOrder = [2][]int{{1, 3, 5, 7, 9, 11, 15, 17, 19, 21}, {2, 4, 6, 8, 10, 12, 14, 16, 18, 20}}

func (nt Net) Frames(sf0, n int) []Frame {
	out := make([]Frame, n)
	pi := [2]int{}
	for i := range out {
		sf := (sf0 + i) % omn.SuperFrames
		f := &out[i]
		f[0] = Slot{Kind: omn.KindFACCH, Data: [omn.DataBytes]byte{omn.TypeIdle, 0, 0x40, 0, 0, 0, 0xCC, 0xCC, 0xCC}}
		f[1] = Slot{Kind: omn.KindFACCH, Data: [omn.DataBytes]byte{omn.TypeIdle, 0, 0x80, 0, 0, 0, 0xCC, 0xCC, 0xCC}}
		for c := 0; c < 2; c++ {
			pp := byte(sf << 3)
			var d [omn.DataBytes]byte
			headAt := [2][2]int{{0, 12}, {6, 18}}[c]
			switch {
			case sf == headAt[0] || sf == headAt[0]+1 || sf == headAt[1] || sf == headAt[1]+1:
				d = [omn.DataBytes]byte{omn.TypeHead1 + byte(sf%2), pp}
			case sf%2 == 0 && sf < 24:
				train := pollOrder[c][pi[c]%len(pollOrder[c])]
				pi[c]++
				op := nt.Ops[train]
				v := byte(op/10)<<4 | byte(op%10)
				if op/10 == 0 {
					v |= 0xA0
				}
				if op%10 == 0 {
					v |= 0x0A
				}
				d = [omn.DataBytes]byte{omn.TypePoll, pp, byte(train), v, 0x10, 0x80, 0, 0, 0, 0, 0, 0xFE}
				if op == 0 {
					d[4], d[5] = 0x20, 0x40
				}
				if nt.Flags[train] {
					d[11] |= 1
				}
			default:
				t := nt.T0.Add(time.Duration(i) * 40 * time.Millisecond)
				d = [omn.DataBytes]byte{omn.TypeTime, pp, 0, 0x80, bcd(t.Year() % 100), bcd(int(t.Month())), bcd(t.Day()), bcd(t.Hour()), bcd(t.Minute()), bcd(t.Second())}
			}
			f[2+c] = Slot{Kind: omn.KindFACCH, Data: d}
		}
	}
	return out
}

func bcd(v int) byte { return byte(v/10)<<4 | byte(v%10) }

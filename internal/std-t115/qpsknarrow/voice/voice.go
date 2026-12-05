package voice

import (
	"github.com/symysak/arib/internal/vocoder/amrwbplus"
	"math"
)

const (
	FrameType = 17
	ISFIndex = 1
	FrameBytes = 30
	RadioFrameSec = 0.080
	MaxGapFrames = 63
)

var Format = amrwbplus.Format{FrameType: FrameType, ISFIndex: ISFIndex, FrameBytes: FrameBytes}

type Assembler struct {
	pending []amrwbplus.Frame
	out     [][]amrwbplus.Frame
	dropped int

	lastT    float64
	lastSN   int
	haveLast bool
	filled   int
	capped   int
}

func (a *Assembler) Push(tSec float64, sn int, voice []byte) {
	if a.haveLast {
		miss := int(math.Round((tSec-a.lastT)/RadioFrameSec)) - 1
		if miss > 0 {
			if miss > MaxGapFrames {
				a.capped += miss - MaxGapFrames
				miss = MaxGapFrames
			}
			s := a.lastSN
			for i := 0; i < miss; i++ {
				s = 1 - s
				a.push1(s, nil)
				a.filled++
			}
		}
	}
	a.lastT = tSec
	a.lastSN = sn
	a.haveLast = true
	a.push1(sn, voice)
}

func (a *Assembler) push1(sn int, voice []byte) {
	mk := func(idx, tfi int) amrwbplus.Frame {
		f := amrwbplus.Frame{TFI: tfi}
		lo, hi := idx*FrameBytes, (idx+1)*FrameBytes
		if len(voice) >= hi {
			f.Payload = voice[lo:hi]
		} else {
			f.Lost = true
			f.Payload = make([]byte, FrameBytes)
		}
		return f
	}
	switch sn {
	case 0:
		if len(a.pending) > 0 {
			a.dropped++
		}
		a.pending = []amrwbplus.Frame{mk(0, 0), mk(1, 1)}
	case 1:
		if len(a.pending) != 2 {
			a.dropped++
			return
		}
		sf := append(a.pending, mk(0, 2), mk(1, 3))
		a.out = append(a.out, sf)
		a.pending = nil
	}
}

func (a *Assembler) PushLost(sn int) { a.push1(sn, nil) }

func (a *Assembler) Filled() int { return a.filled }

func (a *Assembler) Capped() int { return a.capped }

func (a *Assembler) Superframes() [][]amrwbplus.Frame {
	out := a.out
	a.out = nil
	return out
}

func (a *Assembler) Dropped() int { return a.dropped }

package server

import (
	"math"

	"github.com/symysak/arib/internal/std-28/l1"
)


const (
	callIdleSec = 2.0
	mixLagFrames = 2
	callMaxPCM = 8000 * 7200
	slotSec    = l1.FrameSec / 8
	pcmPerSlot = 40
)

type call struct {
	rec      CallRec
	lastGood float64
	startIn  float64
	key      uint16
	hasKey   bool

	hasRef bool
	tref   float64
	next   int
	maxK   int
	frames map[int]*[pcmPerSlot]int32

	pcm []int16

	snrSum, cfoSum [2]float64
	snrN           [2]int
	tpSNR, tpCFO   float64
	tpN            int
	tpT            float64
	lastEmit       float64
}

const (
	trendSec = 0.5
	trendMax = 240
	directSec = 10.0
	callEmitSec = 0.5
)

func (cl *call) addSNR(dir l1.Dir, snr, cfo, wall float64) {
	k := int(dir)
	cl.snrSum[k] += snr
	cl.cfoSum[k] += cfo
	cl.snrN[k]++
	cl.tpSNR += snr
	cl.tpCFO += cfo
	cl.tpN++
	if cl.tpT == 0 {
		cl.tpT = wall
	}
	if wall-cl.tpT >= trendSec {
		cl.rec.Trend = append(cl.rec.Trend, TrendPt{T: wall, SNR: round1(cl.tpSNR / float64(cl.tpN)), CFO: math.Round(cl.tpCFO / float64(cl.tpN))})
		if len(cl.rec.Trend) > trendMax {
			cl.rec.Trend = append(cl.rec.Trend[:0], cl.rec.Trend[len(cl.rec.Trend)-trendMax:]...)
		}
		cl.tpSNR, cl.tpCFO, cl.tpN, cl.tpT = 0, 0, 0, wall
	}
	n := cl.snrN[0] + cl.snrN[1]
	cl.rec.SNR = round1((cl.snrSum[0] + cl.snrSum[1]) / float64(n))
	cl.rec.CFO = math.Round((cl.cfoSum[0] + cl.cfoSum[1]) / float64(n))
	if cl.snrN[0] > 0 {
		cl.rec.SNRDown = round1(cl.snrSum[0] / float64(cl.snrN[0]))
	}
	if cl.snrN[1] > 0 {
		cl.rec.SNRUp = round1(cl.snrSum[1] / float64(cl.snrN[1]))
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func newCall() *call { return &call{frames: map[int]*[pcmPerSlot]int32{}} }

func (cl *call) addVoice(slot int, t float64, pcm []int16) {
	x := t - float64(slot)*slotSec
	if !cl.hasRef {
		cl.tref, cl.hasRef = x, true
	}
	k := int(math.Round((x - cl.tref) / l1.FrameSec))
	if k < cl.next {
		return
	}
	f := cl.frames[k]
	if f == nil {
		f = &[pcmPerSlot]int32{}
		cl.frames[k] = f
	}
	for i := 0; i < len(pcm) && i < pcmPerSlot; i++ {
		f[i] += int32(pcm[i])
	}
	if k > cl.maxK {
		cl.maxK = k
	}
}

func (cl *call) drain(all bool) []int16 {
	if !cl.hasRef {
		return nil
	}
	lim := cl.maxK - mixLagFrames
	if all {
		lim = cl.maxK
	}
	var out []int16
	for ; cl.next <= lim; cl.next++ {
		f := cl.frames[cl.next]
		delete(cl.frames, cl.next)
		for i := 0; i < pcmPerSlot; i++ {
			var v int32
			if f != nil {
				v = f[i]
			}
			out = append(out, int16(max(-32768, min(32767, v))))
		}
	}
	if len(cl.pcm) < callMaxPCM {
		cl.pcm = append(cl.pcm, out...)
	}
	return out
}

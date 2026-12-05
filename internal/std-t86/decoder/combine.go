package decoder

import (
	"math"

	"github.com/symysak/arib/internal/std-t86/control"
	"github.com/symysak/arib/internal/std-t86/fec"
)

const (
	combineTol     = slotSamples / 4
	combineDepth   = 2
	combineGapBits = 12.0
	frameSamples   = 6 * slotSamples
)

type ctlSlot struct {
	pos  int
	sw   string
	soft []float32
}

type ctlCombiner struct {
	hist  []ctlSlot
	sfLen int
	Recovered int
}

func (c *ctlCombiner) observe(msg control.Message) {
	if !msg.CRCOK || msg.BCCH == nil {
		return
	}
	if s := msg.BCCH.SuperframeLenS; s >= 0x09 && s <= 0x1F {
		c.sfLen = (s + 1) * frameSamples
	}
}

func (c *ctlCombiner) find(pos, k int, sw string) []float32 {
	want := pos - k*c.sfLen
	for i := len(c.hist) - 1; i >= 0; i-- {
		h := c.hist[i]
		if h.pos < want-combineTol {
			break
		}
		if h.sw == sw && absInt(h.pos-want) <= combineTol {
			return h.soft
		}
	}
	return nil
}

func (c *ctlCombiner) retry(pos int, sw string, soft []float32, seed int, msg *control.Message) bool {
	if c.sfLen == 0 {
		return false
	}
	acc := append([]float32(nil), soft...)
	for k := 1; k <= combineDepth; k++ {
		prev := c.find(pos, k, sw)
		if len(prev) != len(acc) {
			continue
		}
		for i, v := range prev {
			acc[i] += v
		}
		m, err := control.DecodeSlotSoft(acc, seed, control.CACOffset)
		if err == nil && m.CRCOK && gapBits(acc, soft, seed) <= combineGapBits {
			*msg = m
			c.Recovered++
			return true
		}
	}
	return false
}

func (c *ctlCombiner) push(pos int, sw string, soft []float32) {
	c.hist = append(c.hist, ctlSlot{pos, sw, soft})
	keep := 33 * frameSamples * combineDepth
	if c.sfLen > 0 {
		keep = combineDepth*c.sfLen + combineTol
	}
	i := 0
	for i < len(c.hist) && c.hist[i].pos < pos-keep {
		i++
	}
	if i > 0 {
		c.hist = append(c.hist[:0], c.hist[i:]...)
	}
}

func gapBits(acc, soft []float32, seed int) float64 {
	cs := fec.DescrambleSoft(control.ExtractCACSoft(soft, control.CACOffset), seed)
	info := fec.ControlViterbiDecodeSoft(fec.DescrambleSoft(control.ExtractCACSoft(acc, control.CACOffset), seed))
	code := fec.ControlConvEncode(info)
	_, best := fec.ViterbiDecodeSoft(cs, fec.ControlPolys, fec.ControlK, true)
	var corr, mag float64
	for i, v := range cs {
		if code[i] == 1 {
			corr -= float64(v)
		} else {
			corr += float64(v)
		}
		mag += math.Abs(float64(v))
	}
	if mag == 0 {
		return 0
	}
	return (best - corr) / (2 * mag / float64(len(cs)))
}

func (c *ctlCombiner) reset() { *c = ctlCombiner{Recovered: c.Recovered} }

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

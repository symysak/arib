package server

import (
	"math"

	"github.com/symysak/arib/internal/std-28/modem"
)

const recIQRate = 384000.0

type recDDC struct {
	nco, rot complex128
	n        int
	rs       *modem.Resample
	fsOut    float64
}

func newRecDDC(fsIn, offHz float64) *recDDC {
	w := -2 * math.Pi * offHz / fsIn
	d := &recDDC{nco: 1, rot: complex(math.Cos(w), math.Sin(w)), fsOut: fsIn}
	if fsIn > recIQRate*1.05 {
		d.fsOut = recIQRate
		d.rs = modem.NewResample(fsIn, recIQRate)
	}
	return d
}

func (d *recDDC) Process(x []complex64) []complex64 {
	out := make([]complex64, len(x))
	for i, v := range x {
		out[i] = complex64(complex128(v) * d.nco)
		d.nco *= d.rot
		if d.n++; d.n&1023 == 0 {
			d.nco /= complex(math.Hypot(real(d.nco), imag(d.nco)), 0)
		}
	}
	if d.rs == nil {
		return out
	}
	return d.rs.Run(out)
}

package lcch

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/std-28/l1"
)


func (r *RadioInfo) Complete() bool {
	return r != nil && r.Interval > 0 && r.NSub > 0 && r.NSG > 0 && r.NPCH > 0 && r.NGroup > 0 && r.NBS > 0 && r.NSub > r.NPCH
}

func (r *RadioInfo) Units() int { return r.NSG * r.NGroup }

func (r *RadioInfo) Slots() int { return r.Units() * r.NSub }

func (r *RadioInfo) SuperframeSec() float64 {
	return l1.FrameSec * float64(r.Interval*r.Slots())
}

func (r *RadioInfo) MaxBatterySavingSec() float64 {
	return l1.FrameSec * float64(r.Interval*r.NSub*r.NGroup*r.NBS)
}

func (r *RadioInfo) Groups() int {
	g := r.NPCH * r.NGroup
	if r.Related() {
		g *= 2
	}
	return g
}

func (r *RadioInfo) GroupOf(key int) int {
	if r == nil || r.Groups() <= 0 || key < 0 {
		return 0
	}
	return key%r.Groups() + 1
}

func (r *RadioInfo) Element(k int, f2 bool) (l1.Channel, int) {
	if !r.Complete() {
		return l1.ChUnknown, 0
	}
	k %= r.Slots()
	if k < 0 {
		k += r.Slots()
	}
	u, p := k/r.NSub, k%r.NSub
	lead := r.NSub - r.NPCH
	if p < lead {
		if k == 0 {
			return l1.ChBCCH, 0
		}
		return l1.ChSCCH, 0
	}
	i := (u%r.NGroup)*r.NPCH + (p - lead) + 1
	if r.Related() {
		if f2 {
			return l1.ChPCH, 2 * i
		}
		return l1.ChPCH, 2*i - 1
	}
	return l1.ChPCH, i
}

func (r *RadioInfo) Layout(f2 bool) string {
	if !r.Complete() {
		return ""
	}
	n := r.Slots()
	parts := make([]string, 0, n)
	for k := 0; k < n; k++ {
		ch, g := r.Element(k, f2)
		switch ch {
		case l1.ChBCCH:
			parts = append(parts, "BC")
		case l1.ChSCCH:
			parts = append(parts, "SC")
		default:
			parts = append(parts, fmt.Sprintf("P%d", g))
		}
	}
	return strings.Join(parts, " ")
}

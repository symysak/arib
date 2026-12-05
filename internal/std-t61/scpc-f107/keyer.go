package scpcf107

type Keyer struct {
	fixed, wc int
	ever      bool
	seen      int
	prev      []float32
}

const (
	SearchFree  = 8
	SearchEvery = 64
)

func NewKeyer(fixed, hint int) *Keyer {
	k := &Keyer{fixed: fixed, wc: hint}
	if fixed >= 0 {
		k.wc = fixed
	}
	return k
}

func (k *Keyer) WC() (int, bool) { return k.wc, k.ever }

func (k *Keyer) Gap() { k.prev = nil }

func (k *Keyer) try(raw []float32, f Form, wc int) (Unit, bool) {
	cur := Remask(raw, 0, wc)
	if f.Single {
		if u := DecodeSingle(cur); u.OK {
			return u, true
		}
	}
	if f.Pair && k.prev != nil {
		if u := DecodePair(Remask(k.prev, 0, wc), cur); u.OK {
			return u, true
		}
	}
	return Unit{}, false
}

func (k *Keyer) Feed(raw []float32, f Form, skip int) (u Unit, wc int, ok bool) {
	if len(raw) != TCHBits || !f.Any() {
		k.Gap()
		return Unit{}, 0, false
	}
	defer func() {
		k.prev = nil
		if f.Pair {
			k.prev = append([]float32(nil), raw...)
		}
	}()
	k.seen++
	if k.wc >= 0 {
		if u, ok := k.try(raw, f, k.wc); ok {
			k.ever = true
			return u, k.wc, true
		}
	}
	if k.fixed >= 0 || (!k.ever && k.seen > SearchFree && k.seen%SearchEvery != 0) {
		return Unit{}, 0, false
	}
	hits, hit, hwc := 0, Unit{}, -1
	for w := range Patterns {
		if w == skip || w == k.wc {
			continue
		}
		if u, ok := k.try(raw, f, w); ok {
			hits, hit, hwc = hits+1, u, w
		}
	}
	if hits != 1 {
		return Unit{}, 0, false
	}
	k.wc, k.ever = hwc, true
	return hit, hwc, true
}

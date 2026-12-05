package scpca1u116

type Keyer struct {
	fixed, wc int
	ever      bool
	seen      int
}

const (
	SearchFree  = 32
	SearchEvery = 16
)

func NewKeyer(fixed, hint int) *Keyer {
	k := &Keyer{fixed: fixed, wc: hint}
	if fixed >= 0 {
		k.wc = fixed
	}
	return k
}

func (k *Keyer) WC() (int, bool) { return k.wc, k.ever }

func (k *Keyer) Feed(soft []float32, hard []uint8) (Result, bool) {
	if len(soft) != Bits {
		return Result{}, false
	}
	k.seen++
	sync := IsSync(hard)
	if k.wc >= 0 {
		if r := Decode(soft, k.wc, sync); r.OK() {
			k.ever = true
			return r, true
		}
	}
	if k.fixed >= 0 || (!k.ever && k.seen > SearchFree && k.seen%SearchEvery != 0) {
		return Result{}, false
	}
	r, ok := Search(soft, sync)
	if !ok {
		return Result{}, false
	}
	k.wc, k.ever = r.WC, true
	return r, true
}

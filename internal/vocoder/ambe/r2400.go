package ambe


const Bits2400FEC = 80

const Params2400 = 48

const prot2400 = 20

const coded2400 = (prot2400 + tailBits) * 2

var chanPos2400 = func() (p [Bits2400FEC]int) {
	for i := range p {
		col, row := i/12, i%12
		if row < 8 {
			p[i] = row*7 + col
		} else {
			p[i] = 56 + (row-8)*6 + col
		}
	}
	return p
}()

func Encode2400(params []uint8) []uint8 {
	coded := make([]uint8, 0, Bits2400FEC)
	s := uint8(0)
	for i := 0; i < prot2400+tailBits; i++ {
		b := uint8(0)
		if i < prot2400 {
			b = params[i] & 1
		}
		tr := trans[s][b]
		coded = append(coded, tr.out>>1, tr.out&1)
		s = tr.next
	}
	for _, b := range params[prot2400:Params2400] {
		coded = append(coded, b&1)
	}
	ch := make([]uint8, Bits2400FEC)
	for i, b := range coded {
		ch[chanPos2400[i]] = b
	}
	return ch
}

func Decode2400(ch []uint8) (params []uint8, dist int) {
	var coded [Bits2400FEC]uint8
	for i := range coded {
		coded[i] = ch[chanPos2400[i]] & 1
	}
	const inf = 1 << 30
	var metric [64]int
	for i := 1; i < 64; i++ {
		metric[i] = inf
	}
	const steps = prot2400 + tailBits
	var from [steps][64]uint8
	for k := 0; k < steps; k++ {
		rx := coded[2*k]<<1 | coded[2*k+1]
		var next [64]int
		for i := range next {
			next[i] = inf
		}
		maxIn := 1
		if k >= prot2400 {
			maxIn = 0
		}
		for s := 0; s < 64; s++ {
			if metric[s] >= inf {
				continue
			}
			for b := 0; b <= maxIn; b++ {
				tr := trans[s][b]
				d := metric[s] + int((tr.out^rx)>>1) + int((tr.out^rx)&1)
				if d < next[tr.next] {
					next[tr.next] = d
					from[k][tr.next] = uint8(s)
				}
			}
		}
		metric = next
	}
	params = make([]uint8, Params2400)
	s := uint8(0)
	for k := steps - 1; k >= 0; k-- {
		ps := from[k][s]
		if k < prot2400 {
			params[k] = s & 1
		}
		s = ps
	}
	copy(params[prot2400:], coded[coded2400:])
	return params, metric[0]
}

package msgu116

import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/bitpack"
	"github.com/symysak/arib/internal/data"
	"github.com/symysak/arib/internal/sjis"
	scpca1u116 "github.com/symysak/arib/internal/std-t61/scpc-a1u116"
)

const Name = "msg-u116"

const (
	PartSec = 60
	RepeatSec = 60
	ackMark = 0x5102
	splitType = 0x4E
)

func init() {
	for _, ch := range []data.Channel{scpca1u116.Channel, scpca1u116.SyncChannel} {
		data.Register(data.Format{
			Name:  Name,
			Desc:  "付録 1 の U（u116: データ 116 + CRC-12 の了解・結合・分割文・位置、s100: 同期のフレームの位置）",
			Ch:    ch,
			New:   func(data.Options) (data.Reader, error) { return &reader{seen: map[string]float64{}}, nil },
			Probe: probe,
		})
	}
}

func bits(b []uint8, from, n int) int {
	v := 0
	for _, x := range b[from : from+n] {
		v = v<<1 | int(x&1)
	}
	return v
}

func bitStr(b []uint8, from, n int) string {
	var sb strings.Builder
	for _, x := range b[from : from+n] {
		sb.WriteByte('0' + x&1)
	}
	return sb.String()
}

func probe(frames []data.Frame) (ok, n int) {
	for _, f := range frames {
		if len(f.Bits) != scpca1u116.InfoBits && len(f.Bits) != scpca1u116.SyncInfoBits {
			continue
		}
		n++
		if scpca1u116.Poly(f.Bits) != 0 {
			ok++
		}
	}
	return
}

func Lat(v int) float64 { return float64(v|1<<22) / 180000 }
func Lon(v int) float64 { return float64(v|1<<24) / 180000 }

type asm struct {
	split bool
	need  int
	num   int
	parts map[int][]uint8
	tags  map[int]int
	t0    float64
}

type reader struct {
	cur  *asm
	seen map[string]float64
}

func (r *reader) Read(f data.Frame) []data.Event {
	b := f.Bits
	if r.cur != nil && (f.TimeSec-r.cur.t0 > PartSec || f.TimeSec < r.cur.t0) {
		r.cur = nil
	}
	switch len(b) {
	case scpca1u116.SyncInfoBits:
		if scpca1u116.Poly(b) == 0 || r.dup(b, f.TimeSec) {
			return nil
		}
		return r.sync(f)
	case scpca1u116.InfoBits:
	default:
		return nil
	}
	switch scpca1u116.Poly(b) {
	case scpca1u116.PolyA:
		if bits(b, 16, 16) == ackMark {
			if r.dup(b, f.TimeSec) {
				return nil
			}
			no := bits(b, 5, 11)
			return []data.Event{{Kind: data.KindMessage, No: f.No, TimeSec: f.TimeSec, Format: Name, From: fmt.Sprintf("番号 %d", no),
				Label: strings.TrimSpace(fmt.Sprintf("%04d-了解 %s", no, f.Route)), Raw: bitpack.ToBytes(b),
				Rows: []data.Row{{Name: "番号（5〜15）", Bits: bitStr(b, 5, 11), Text: fmt.Sprint(no)}, {Name: "了解の印（16〜31）", Bits: bitStr(b, 16, 16), Text: "0x5102"}}}}
		}
		return r.comb(f)
	case scpca1u116.PolyB:
		return r.splitPart(f)
	}
	return nil
}

func (r *reader) dup(b []uint8, t float64) bool {
	for k, s := range r.seen {
		if t-s > RepeatSec || t < s {
			delete(r.seen, k)
		}
	}
	k := fmt.Sprintf("%X", bitpack.ToBytes(b))
	if _, ok := r.seen[k]; ok {
		return true
	}
	r.seen[k] = t
	return false
}

func (r *reader) comb(f data.Frame) []data.Event {
	b := f.Bits
	n, tag := bits(b, 26, 6), bits(b, 112, 4)
	switch {
	case n == 0 && tag != 0:
		need := bits(b, 42, 6)
		r.cur = nil
		if need < 2 {
			return nil
		}
		r.cur = &asm{need: need, num: bits(b, 5, 11), parts: map[int][]uint8{0: b[32:112]}, tags: map[int]int{0: tag}, t0: f.TimeSec}
		return nil
	case r.cur == nil || r.cur.split || n == 0 || n >= r.cur.need:
		return nil
	}
	a := r.cur
	a.parts[n], a.tags[n], a.num = b[32:112], tag, bits(b, 5, 11)
	if len(a.parts) < a.need {
		return nil
	}
	r.cur = nil
	var A []uint8
	tags := make([]int, a.need)
	for k := range a.need {
		A = append(A, a.parts[k]...)
		tags[k] = a.tags[k]
	}
	return combEvents(f, A, tags, a.num)
}

func combText(A []uint8, tags []int) (head, length int, delim string, ok bool) {
	kind := bits(A, 0, 4)
	k0 := -1
	for k, t := range tags {
		hit := false
		switch kind {
		case 1:
			if k == 0 && t == 9 {
				return 0, 0, "", false
			}
			hit = t == 2 || t == 4
		case 2, 4, 5:
			hit = t == 4
		case 9:
			hit = k == 1 && t == 9
		}
		if !hit {
			continue
		}
		h := 10*k + 2
		if kind == 4 {
			h = 10 * k
		}
		if kind == 9 {
			h = 10
		}
		if h == 0 {
			continue
		}
		head, k0 = h, k
		break
	}
	if k0 < 0 {
		return 0, 0, "", false
	}
	end := 10 * len(tags)
	for k := k0 + 1; k < len(tags); k++ {
		if t := tags[k]; t != 1 && t != 2 && t != 4 && t != 9 {
			end = 10 * k
			break
		}
	}
	length = end - head
	if kind == 9 {
		length -= 20
	}
	delim = ">"
	if kind == 4 {
		delim = ":"
	}
	return head, length, delim, length > 0
}

func combEvents(f data.Frame, A []uint8, tags []int, num int) []data.Event {
	from := fmt.Sprintf("番号 %d", num)
	var evs []data.Event
	head, length, delim, ok := combText(A, tags)
	if ok {
		text := sjisText(A, head, length)
		evs = append(evs, data.Event{Kind: data.KindMessage, No: f.No, TimeSec: f.TimeSec, Format: Name, From: from, Count: len(tags),
			Label: fmt.Sprintf("%d%s%s", num, delim, text), Raw: bitpack.ToBytes(A),
			Rows: []data.Row{{Name: "種別（A[0..3]）", Text: fmt.Sprint(bits(A, 0, 4))}, {Name: "枚数・札", Text: fmt.Sprintf("%d 枚・%v", len(tags), tags)},
				{Name: "本文", Text: text}}})
	}
	for k, t := range tags {
		o := 80 * k
		if t != 0 || bits(A, o+4, 4) >= 3 {
			continue
		}
		lon, lat := Lon(bits(A, o+8, 24)), Lat(bits(A, o+34, 22))
		evs = append(evs, posEvent(f, from, fmt.Sprintf("番号 %d の位置（結合の %d 枚目）", num, k+1), lat, lon, -1, A[o:o+80]))
	}
	return evs
}

func (r *reader) splitPart(f data.Frame) []data.Event {
	b := f.Bits
	if bits(b, 16, 8) != splitType {
		return nil
	}
	m, num := bits(b, 112, 4), bits(b, 6, 10)
	if a := r.cur; a != nil && a.split && a.num == num && m != 0 {
		if m >= a.need {
			return nil
		}
		a.parts[m] = b[24:112]
		if len(a.parts) < a.need {
			return nil
		}
		r.cur = nil
		var A []uint8
		for k := range a.need {
			A = append(A, a.parts[k]...)
		}
		return splitEvents(f, A, a.need-1, num)
	}
	r.cur = nil
	if m != 0 {
		return nil
	}
	if last := bits(b, 40, 4); last >= 3 {
		r.cur = &asm{split: true, need: last + 1, num: num, parts: map[int][]uint8{0: b[24:112]}, t0: f.TimeSec}
	}
	return nil
}

func splitEvents(f data.Frame, A []uint8, last, num int) []data.Event {
	from := fmt.Sprintf("番号 %d", num)
	max := 11*last - 30
	var raw []byte
	for i := 0; i < max && 328+8*i+8 <= len(A); i++ {
		raw = append(raw, byte(bits(A, 328+8*i, 8)))
	}
	for len(raw) > 0 && raw[len(raw)-1] == 0 {
		raw = raw[:len(raw)-1]
	}
	if len(raw) == 0 {
		return nil
	}
	text := clean(raw)
	return []data.Event{
		{Kind: data.KindMessage, No: f.No, TimeSec: f.TimeSec, Format: Name, From: from, Count: last + 1,
			Label: fmt.Sprintf("%d>%s", num, text), Raw: bitpack.ToBytes(A),
			Rows: []data.Row{{Name: "枚数", Text: fmt.Sprint(last + 1)}, {Name: "本文", Text: text}}},
		posEvent(f, from, fmt.Sprintf("番号 %d の位置（分割文）", num), Lat(bits(A, 112, 22)), Lon(bits(A, 88, 24)), -1, A[88:134]),
	}
}

func (r *reader) sync(f data.Frame) []data.Event {
	b := f.Bits
	num := bits(b, 6, 10)
	st := 0
	if b[19] == 1 {
		st = 1 + int(b[18])
	}
	from := fmt.Sprintf("番号 %d", num)
	rows := []data.Row{
		{Name: "番号（6〜15）", Bits: bitStr(b, 6, 10), Text: fmt.Sprint(num)},
		{Name: "旗（17〜24）", Bits: bitStr(b, 17, 8)},
		{Name: "状態（18〜19）", Text: fmt.Sprint(st)},
	}
	if b[23] == 0 {
		return []data.Event{{Kind: data.KindPosition, No: f.No, TimeSec: f.TimeSec, Format: Name, From: from,
			Label: fmt.Sprintf("番号 %d の通報（位置なし・状態 %d）", num, st), Raw: bitpack.ToBytes(b), Rows: rows}}
	}
	hd := float64(bits(b, 88, 3) * 45)
	ev := posEvent(f, from, fmt.Sprintf("番号 %d の位置（状態 %d・方位 %.0f°）", num, st, hd), Lat(bits(b, 64, 22)), Lon(bits(b, 40, 24)), hd, b)
	ev.Rows = append(rows, ev.Rows...)
	return []data.Event{ev}
}

func posEvent(f data.Frame, from, label string, lat, lon, heading float64, raw []uint8) data.Event {
	return data.Event{Kind: data.KindPosition, No: f.No, TimeSec: f.TimeSec, Format: Name, From: from, Label: label,
		Pos: &data.Position{Lat: lat, Lon: lon, Heading: heading}, Raw: bitpack.ToBytes(raw),
		Rows: []data.Row{{Name: "緯度", Text: fmt.Sprintf("%.6f°", lat)}, {Name: "経度", Text: fmt.Sprintf("%.6f°", lon)},
			{Name: "測地系", Text: "分からない（世界測地系として出す）"}}}
}

func sjisText(A []uint8, head, length int) string {
	var raw []byte
	for i := range length {
		p := 8 * (head + i)
		if p+8 > len(A) {
			break
		}
		raw = append(raw, byte(bits(A, p, 8)))
	}
	return clean(raw)
}

func clean(raw []byte) string {
	s, _ := sjis.Decode(raw)
	s = strings.Map(func(c rune) rune {
		if c < 0x20 {
			return ' '
		}
		return c
	}, s)
	return strings.TrimRight(s, " ")
}

package server

import (
	"sort"
	"time"

	"github.com/symysak/arib/internal/iqsrc"
	"github.com/symysak/arib/internal/omn"
	"github.com/symysak/arib/internal/omn/dsp"
)

const (
	originScanSec = 180.0
	originSpanSec = 3.0
	originMaxCands = 3
)

func netOrigin(path string, o iqsrc.Options, centerHz float64, chans []float64) (time.Time, bool) {
	var offs []float64
	if len(chans) > 0 && centerHz > 0 {
		for _, mhz := range chans {
			offs = append(offs, mhz*1e6-centerHz)
		}
	} else {
		offs = scanOffsets(path, o)
		if len(offs) > originMaxCands {
			offs = offs[:originMaxCands]
		}
		offs = append(offs, 0)
	}
	for _, off := range offs {
		if t, ok := netOriginAt(path, o, off); ok {
			return t, true
		}
	}
	return time.Time{}, false
}

func scanOffsets(path string, o iqsrc.Options) []float64 {
	src, err := iqsrc.Open(path, iqsrc.Options{SampleRate: o.SampleRate, Format: o.Format})
	if err != nil {
		return nil
	}
	defer src.Close()
	rate := src.SampleRate()
	sc := newScanner(rate, 0)
	for read := 0; float64(read) < rate; {
		iq, rerr := src.Read(scanFFT * (scanFramesPerFeed + 1) / 2)
		read += len(iq)
		sc.Feed(iq)
		if rerr != nil || len(iq) == 0 {
			break
		}
	}
	return sc.Candidates()
}

func netOriginAt(path string, o iqsrc.Options, offHz float64) (time.Time, bool) {
	src, err := iqsrc.Open(path, iqsrc.Options{SampleRate: o.SampleRate, Format: o.Format})
	if err != nil {
		return time.Time{}, false
	}
	defer src.Close()
	rate := src.SampleRate()
	if rate <= 0 {
		return time.Time{}, false
	}
	d := dsp.New(dsp.Config{SampleRate: rate, OffsetHz: offHz})
	var (
		cands []time.Time
		first = -1.0
		total int64
	)
	chunk := int(rate * 0.1)
	for float64(total) < originScanSec*rate {
		iq, rerr := src.Read(chunk)
		total += int64(len(iq))
		for _, s := range d.Process(iq) {
			if s.Soft == nil || s.Tmpl.Kind != omn.KindFACCH {
				continue
			}
			f := omn.DecodeFACCH(omn.DescrambleSoft(s.Soft))
			if !f.OK {
				continue
			}
			m := omn.ParseMessage(f.Data)
			if m.Type != omn.TypeTime || m.Time.IsZero() {
				continue
			}
			if first < 0 {
				first = s.TimeSec
			}
			cands = append(cands, m.Time.Add(-time.Duration(s.TimeSec*float64(time.Second))))
		}
		if first >= 0 && float64(total)/rate-first > originSpanSec {
			break
		}
		if rerr != nil || len(iq) == 0 {
			break
		}
	}
	return pickOrigin(cands)
}

func pickOrigin(cands []time.Time) (time.Time, bool) {
	if len(cands) == 0 {
		return time.Time{}, false
	}
	s := append([]time.Time{}, cands...)
	sort.Slice(s, func(i, j int) bool { return s[i].Before(s[j]) })
	med := s[len(s)/2]
	var best time.Time
	for _, c := range s {
		if d := c.Sub(med); d >= -2*time.Second && d <= 2*time.Second && c.After(best) {
			best = c
		}
	}
	return best, true
}

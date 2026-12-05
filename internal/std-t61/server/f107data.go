package server


import (
	"fmt"
	"strings"

	"github.com/symysak/arib/internal/data"
	dec "github.com/symysak/arib/internal/std-t61/decoder"
	"github.com/symysak/arib/internal/std-t61/l1"
	scpcf107 "github.com/symysak/arib/internal/std-t61/scpc-f107"
)

type f107Data struct {
	key *scpcf107.Keyer
	rd  *data.Station
	ok  bool
	std bool
	grp, id int
}

func (p *Pipeline) newF107(mhz float64) *f107Data {
	wc, hint := -1, -1
	if w, ok := p.stationWC(mhz); ok {
		wc = w
	} else if p.led != nil {
		if _, w := p.led.Codec(mhz); w >= 0 {
			hint = w
		}
	}
	return &f107Data{key: scpcf107.NewKeyer(wc, hint), rd: data.NewStation(scpcf107.Channel, dataSpec(scpcf107.Channel, p.cfg.DataFormat)), grp: -1, id: -1}
}

func stdReadable(f dec.Frame) bool {
	return (f.SACCH != nil && f.SACCH.OK) || (f.FACCH != nil && f.FACCH.OK) || (f.NV2 != nil && f.NV2.OK)
}

func (p *Pipeline) onF107(s *stationState, f dec.Frame) {
	if f.A1RICH != nil || strings.EqualFold(p.cfg.DataFormat, data.Off) {
		return
	}
	if s.f107 == nil {
		s.f107 = p.newF107(s.st.MHz)
	}
	d := s.f107
	if !d.ok && (d.std || stdReadable(f)) {
		d.std = true
		return
	}
	if f.Kind == l1.KindSyncBurst && d.ok && len(f.SBPI) > 0 {
		wc, _ := d.key.WC()
		if info, ok := scpcf107.DecodePICH(f.SBPI, wc); ok {
			if g, id := scpcf107.CallIDs(info); g != d.grp || id != d.id {
				d.grp, d.id = g, id
				p.addLogFor(s.st.Idx, "data", "%.4f MHz 呼の番号 GRP %04d ID %04d（同期バーストの PI）", s.st.MHz, g, id)
			}
		}
		return
	}
	form := scpcf107.FormOf(f.RICH.Raw)
	if f.Kind != l1.KindService || !f.RICH.OK || len(f.TCHSoft) != scpcf107.TCHBits || !form.Any() {
		d.key.Gap()
		return
	}
	raw := scpcf107.Remask(f.TCHSoft, f.TCHInit, 0)
	u, wc, ok := d.key.Feed(raw, form, f.TCHInit)
	if !ok {
		return
	}
	d.ok = true
	if s.a1 == nil {
		s.a1 = p.newA1Data(s.st.MHz)
	}
	slot := scpcf107.SlotOther
	if form.Text && !u.Pair {
		slot = scpcf107.SlotText
	}
	for _, ev := range d.rd.Read(data.Frame{Ch: scpcf107.Channel, No: f.Number, TimeSec: f.TimeSec, Bits: u.Info, Slot: slot}) {
		p.onDataEvent(s, ev)
	}
	p.mu.Lock()
	s.st.Ext["u_key"] = fmt.Sprintf("%s wc=%d", scpcf107.Name, wc)
	if n := d.rd.Format(); n != "" {
		s.st.Ext["data_format"] = n
	}
	s.dirty = true
	p.mu.Unlock()
}

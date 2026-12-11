package iqsrc

import "time"

type lossMeter struct {
	fs       float64
	start    time.Time
	got      int64
	base     float64
	hasBase  bool
	mins     []float64
	winEnd   time.Time
	winMin   float64
	lost     float64
	warmDone bool
}

const (
	lossWarm    = 2 * time.Second
	lossWindow  = 2 * time.Second
	lossWindows = 30
	lossJump    = 0.003
)

func newLossMeter(fs float64) *lossMeter { return &lossMeter{fs: fs} }

func (m *lossMeter) add(n int, at time.Time) {
	if m.start.IsZero() {
		m.start = at
		return
	}
	if !m.warmDone {
		if at.Sub(m.start) < lossWarm {
			return
		}
		m.warmDone = true
		m.start, m.got = at, 0
		m.winEnd, m.winMin = at.Add(lossWindow), 0
		return
	}
	m.got += int64(n)
	d := at.Sub(m.start).Seconds() - float64(m.got)/m.fs
	if d < m.winMin || m.winEnd.IsZero() {
		m.winMin = d
	}
	if at.Before(m.winEnd) {
		return
	}
	m.mins = append(m.mins, m.winMin)
	if len(m.mins) > lossWindows {
		m.mins = m.mins[1:]
	}
	if len(m.mins) == lossWindows {
		floor := m.mins[0]
		for _, v := range m.mins[1:] {
			floor = min(floor, v)
		}
		switch {
		case !m.hasBase:
			m.base, m.hasBase = floor, true
		case floor-m.base >= lossJump:
			m.lost += floor - m.base
			m.base = floor
		default:
			m.base = floor
		}
	}
	m.winEnd = at.Add(lossWindow)
	m.winMin = d
}

func (m *lossMeter) lostSec() float64 { return m.lost }

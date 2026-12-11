package server

import (
	"math"
	"runtime/metrics"
	"sync"
	"time"
)

type cpuMeter struct {
	mu   sync.Mutex
	at   time.Time
	busy float64
}

var cpuSamples = []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}, {Name: "/cpu/classes/idle:cpu-seconds"}}

func (c *cpuMeter) percent() float64 {
	busy, ok := cpuSeconds()
	if !ok {
		s := append([]metrics.Sample(nil), cpuSamples...)
		metrics.Read(s)
		if s[0].Value.Kind() == metrics.KindFloat64 && s[1].Value.Kind() == metrics.KindFloat64 {
			busy = s[0].Value.Float64() - s[1].Value.Float64()
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	p := 0.0
	if !c.at.IsZero() {
		if dt := now.Sub(c.at).Seconds(); dt > 0.05 {
			p = math.Round((busy-c.busy)/dt*1000) / 10
		}
	}
	if c.at.IsZero() || now.Sub(c.at) > 500*time.Millisecond {
		c.at, c.busy = now, busy
	}
	return math.Max(p, 0)
}

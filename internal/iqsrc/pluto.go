package iqsrc

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)


const (
	plutoDefaultHost = "192.168.2.1"
	plutoDefaultPort = 30431
	plutoPhy         = "ad9361-phy"
	plutoXO          = 40e6
	plutoRx          = "cf-ad9361-lpc"
	plutoMinRate = 2.084e6
	plutoDefaultRate = 4e6
	plutoCheckSec = 1.0
)

func IsPluto(spec string) bool { return strings.HasPrefix(spec, "pluto://") }

func Tunable(spec string) bool { return strings.HasPrefix(spec, "rtltcp://") || IsPluto(spec) }

type iiodLink interface {
	io.Reader
	io.Writer
	SetDeadline(t time.Time) error
	Close() error
}

type iiodConn struct {
	mu   sync.Mutex
	conn iiodLink
	r    *bufio.Reader
}

func newIIODConn(l iiodLink) *iiodConn { return &iiodConn{conn: l, r: bufio.NewReaderSize(l, 1<<16)} }

func dialIIOD(addr string) (*iiodConn, error) {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("pluto: iiod（%s）へ繋げない: %w", addr, err)
	}
	return newIIODConn(c), nil
}

var plutoUSBOpen func(serial string) (ctl, data iiodLink, closeDev func(), err error)

type sampleFmt int

const (
	fmtS16 sampleFmt = iota
	fmtCS8
	fmtS8
)

func (f sampleFmt) bytes() int {
	if f == fmtS16 {
		return 4
	}
	return 2
}

func (f sampleFmt) mask() string {
	if f == fmtCS8 {
		return "00000001"
	}
	return "00000003"
}

func (f sampleFmt) String() string {
	return [...]string{"16 ビット", "8 ビット（tezuka）", "8 ビット（le:S8/8）"}[f]
}

func (c *iiodConn) cmd(line string, data []byte) (int, error) {
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	if _, err := io.WriteString(c.conn, line+"\r\n"); err != nil {
		return 0, err
	}
	if len(data) > 0 {
		if _, err := c.conn.Write(data); err != nil {
			return 0, err
		}
	}
	return c.readInt()
}

func (c *iiodConn) readInt() (int, error) {
	for {
		s, err := c.r.ReadString('\n')
		if err != nil {
			return 0, err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("pluto: iiod の応答が整数ではない: %q", s)
		}
		return v, nil
	}
}

func errno(cmd string, v int) error {
	return fmt.Errorf("pluto: %s が失敗した（errno %d）", cmd, -v)
}

func (c *iiodConn) writeAttr(dev, dir, ch, attr, val string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	line := fmt.Sprintf("WRITE %s %s %s %s %d", dev, dir, ch, attr, len(val))
	v, err := c.cmd(line, []byte(val))
	if err != nil {
		return fmt.Errorf("pluto: %s: %w", line, err)
	}
	if v < 0 {
		return errno(fmt.Sprintf("%s %s %s = %s", dev, ch, attr, val), v)
	}
	return nil
}

func (c *iiodConn) writeDevAttr(dev, attr, val string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	line := fmt.Sprintf("WRITE %s %s %d", dev, attr, len(val))
	v, err := c.cmd(line, []byte(val))
	if err != nil {
		return fmt.Errorf("pluto: %s: %w", line, err)
	}
	if v < 0 {
		return errno(fmt.Sprintf("%s %s = %s", dev, attr, val), v)
	}
	return nil
}

func (c *iiodConn) readAttr(dev, dir, ch, attr string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	line := fmt.Sprintf("READ %s %s %s %s", dev, dir, ch, attr)
	n, err := c.cmd(line, nil)
	if err != nil {
		return "", fmt.Errorf("pluto: %s: %w", line, err)
	}
	if n < 0 {
		return "", errno(line, n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c.r, b); err != nil {
		return "", err
	}
	_, _ = c.r.ReadString('\n')
	return strings.TrimRight(string(b), "\x00\n"), nil
}

func (c *iiodConn) close() error { return c.conn.Close() }

type plutoSource struct {
	spec   string
	ctl    *iiodConn
	data   *iiodConn
	sf     sampleFmt
	usb    bool
	devOff func()
	done   chan struct{}
	opMu   sync.Mutex
	closed bool
	ppm    float64
	fs     float64
	feed   *tuneFeed
	q      chan []complex64
	pend   []complex64
	errc   chan error
	stop   chan struct{}
	once   sync.Once
	dropMu sync.Mutex
	drops  int64
	loss   *lossMeter
	gain   string
}

var plutoBufSec = 0.05

func plutoBufSamples(fs float64, bytesPer int) int {
	n := int(fs * plutoBufSec)
	unit := 65536 / bytesPer
	n = (n + unit - 1) / unit * unit
	if max := (1 << 20) / bytesPer; n > max {
		n = max
	}
	if n < unit {
		n = unit
	}
	return n
}

var plutoQueueSec = 0.5

var plutoKernelBufs = 4

func plutoQueueLen(n int, fs float64) int {
	k := int(math.Ceil(plutoQueueSec * fs / float64(n)))
	if k < 4 {
		k = 4
	}
	return k
}

func openPluto(spec, format string, fs, freqHz, gainDB float64, agc bool, ppm float64) (*plutoSource, error) {
	hp := strings.TrimPrefix(spec, "pluto://")
	hp = strings.TrimSuffix(hp, "/")
	if fs > 0 && fs < plutoMinRate {
		return nil, fmt.Errorf("pluto: レート %.0f S/s は低すぎる（%.3f MS/s 以上。それより下は AD9361 に FIR の間引きが要る）", fs, plutoMinRate/1e6)
	}
	p := &plutoSource{spec: spec, fs: fs, feed: newTuneFeed(),
		errc: make(chan error, 1), stop: make(chan struct{})}
	switch format {
	case "", "s16", "cs16", "cf32", "auto":
	case "cs8":
		p.sf = fmtCS8
	case "s8":
		p.sf = fmtS8
	default:
		return nil, fmt.Errorf("pluto: ,fmt=%s は分からない（省略 = 16 ビット・cs8 = tezuka の 8 ビット・s8 = le:S8/8）", format)
	}
	if hp == "usb" || strings.HasPrefix(hp, "usb:") {
		if plutoUSBOpen == nil {
			return nil, errors.New("pluto: USB 直結（pluto://usb）は -tags plutousb でビルドしたときだけ使える（cgo と libusb が要る）")
		}
		c, d, off, err := plutoUSBOpen(strings.TrimPrefix(strings.TrimPrefix(hp, "usb"), ":"))
		if err != nil {
			return nil, err
		}
		p.ctl, p.data, p.devOff, p.usb = newIIODConn(c), newIIODConn(d), off, true
	} else {
		if hp == "" {
			hp = plutoDefaultHost
		}
		if _, _, err := net.SplitHostPort(hp); err != nil {
			hp = net.JoinHostPort(hp, strconv.Itoa(plutoDefaultPort))
		}
		var err error
		if p.ctl, err = dialIIOD(hp); err != nil {
			return nil, err
		}
		if p.data, err = dialIIOD(hp); err != nil {
			p.ctl.close()
			return nil, err
		}
	}
	fail := func(err error) (*plutoSource, error) {
		p.data.close()
		p.ctl.close()
		if p.devOff != nil {
			p.devOff()
		}
		return nil, err
	}
	if p.sf == fmtS16 {
		if s8, err := p.declaresS8(); err != nil {
			return fail(err)
		} else if s8 {
			p.sf = fmtS8
		}
	}
	if p.fs <= 0 {
		switch {
		case !p.usb:
			p.fs = plutoDefaultRate
		case p.sf == fmtS16:
			p.fs = 7e6
		default:
			p.fs = 13.824e6
		}
	}
	fs = p.fs
	if ppm != 0 {
		xo := int64(math.Round(plutoXO * (1 - ppm*1e-6)))
		if err := p.ctl.writeDevAttr(plutoPhy, "xo_correction", strconv.FormatInt(xo, 10)); err != nil {
			return fail(err)
		}
		p.ppm = ppm
	}
	if err := p.setup(freqHz, gainDB, agc); err != nil {
		return fail(err)
	}
	n := plutoBufSamples(fs, p.sf.bytes())
	p.data.mu.Lock()
	_, _ = p.data.cmd(fmt.Sprintf("SET %s BUFFERS_COUNT %d", plutoRx, plutoKernelBufs), nil)
	v, err := p.data.cmd(fmt.Sprintf("OPEN %s %d %s", plutoRx, n, p.sf.mask()), nil)
	p.data.mu.Unlock()
	if err == nil && v < 0 {
		err = errno("OPEN "+plutoRx, v)
	}
	if err != nil {
		return fail(err)
	}
	p.q = make(chan []complex64, plutoQueueLen(n, fs))
	p.done = make(chan struct{})
	go p.loop(n)
	if err := p.checkRate(); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

func (p *plutoSource) declaresS8() (bool, error) {
	c := p.ctl
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.cmd("PRINT", nil)
	if err != nil {
		return false, fmt.Errorf("pluto: PRINT: %w", err)
	}
	if n <= 0 {
		return false, nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c.r, b); err != nil {
		return false, err
	}
	_, _ = c.r.ReadString('\n')
	x := string(b)
	i := strings.Index(x, `name="`+plutoRx+`"`)
	if i < 0 {
		return false, nil
	}
	x = x[i:]
	j := strings.Index(x, `id="voltage0"`)
	if j < 0 {
		return false, nil
	}
	x = x[j:]
	if k := strings.Index(x, "format=\""); k >= 0 {
		f := x[k+8:]
		if e := strings.IndexByte(f, '"'); e >= 0 {
			return strings.Contains(strings.ToUpper(f[:e]), "S8/8"), nil
		}
	}
	return false, nil
}

func (p *plutoSource) checkRate() error {
	if plutoCheckSec <= 0 {
		return nil
	}
	best := 0.0
	for w := 0; w < 3; w++ {
		var n int
		t0 := time.Now()
		for time.Since(t0).Seconds() < plutoCheckSec {
			select {
			case b := <-p.q:
				n += len(b)
			case err := <-p.errc:
				return err
			case <-time.After(time.Second):
			}
		}
		got := float64(n) / time.Since(t0).Seconds()
		if got >= 0.9*p.fs {
			return nil
		}
		best = math.Max(best, got)
	}
	if best == 0 {
		return errors.New("pluto: 標本が届かない")
	}
	lim := "ネットワーク経由は 4.5 MS/s 前後、USB 直結 pluto://usb は 7.5 MS/s 前後（16 ビット）"
	if p.sf != fmtS16 {
		lim = "8 ビットのファームの USB 直結で 15 MS/s 前後"
	}
	return fmt.Errorf("pluto: %.2f MS/s を頼んだが 3 秒測っても %.2f MS/s しか届かない（上限は %s。"+
		"足りない分は黙って欠けるので開かない）。,fs= を %.1f MS/s 以下にすること", p.fs/1e6, best/1e6, lim, math.Floor(best*0.95/1e5)/10)
}

func (p *plutoSource) setup(freqHz, gainDB float64, agc bool) error {
	rate := strconv.FormatInt(int64(math.Round(p.fs)), 10)
	if err := p.ctl.writeAttr(plutoPhy, "INPUT", "voltage0", "sampling_frequency", rate); err != nil {
		return err
	}
	bw := math.Min(math.Max(p.fs, 200e3), 56e6)
	if err := p.ctl.writeAttr(plutoPhy, "INPUT", "voltage0", "rf_bandwidth", strconv.FormatInt(int64(bw), 10)); err != nil {
		return err
	}
	if freqHz > 0 {
		if err := p.SetFreq(freqHz); err != nil {
			return err
		}
	}
	return p.SetGain(gainDB, agc)
}

const plutoReadAhead = 2

func (p *plutoSource) loop(n int) {
	defer close(p.done)
	bytes := n * p.sf.bytes()
	buf := make([]byte, bytes)
	c := p.data
	first := true
	asked := 0
	fail := func(err error) {
		select {
		case p.errc <- err:
		default:
		}
	}
	for {
		stopping := false
		select {
		case <-p.stop:
			stopping = true
		default:
		}
		if stopping {
			for ; asked > 0; asked-- {
				if _, err := p.recvbuf(c, buf); err != nil {
					return
				}
			}
			return
		}
		for asked < plutoReadAhead {
			if err := p.askbuf(c, len(buf)); err != nil {
				fail(err)
				return
			}
			asked++
		}
		got, err := p.recvbuf(c, buf)
		at := time.Now()
		asked--
		if err == nil && first && p.sf == fmtCS8 && looksSignExtended12(buf[:got]) {
			err = errors.New("pluto: ,fmt=cs8 だが届いた語が 12 ビットの符号拡張（上位バイトが符号だけ）。ファームが 8 ビットのモードに入っていない（tezuka_fw か？）")
		}
		first = false
		if err != nil {
			fail(err)
			return
		}
		p.dropMu.Lock()
		if p.loss == nil {
			p.loss = newLossMeter(p.fs)
		}
		p.loss.add(got/p.sf.bytes(), at)
		p.dropMu.Unlock()
		out := p.convert(buf[:got])
		for {
			select {
			case p.q <- out:
			default:
				select {
				case <-p.q:
					p.dropMu.Lock()
					p.drops++
					p.dropMu.Unlock()
				default:
				}
				continue
			}
			break
		}
	}
}

func (p *plutoSource) convert(b []byte) []complex64 {
	switch p.sf {
	case fmtCS8, fmtS8:
		out := make([]complex64, len(b)/2)
		for i := range out {
			out[i] = complex(float32(int8(b[2*i]))/128, float32(int8(b[2*i+1]))/128)
		}
		return out
	}
	out := make([]complex64, len(b)/4)
	for i := range out {
		re := int16(binary.LittleEndian.Uint16(b[4*i:]))
		im := int16(binary.LittleEndian.Uint16(b[4*i+2:]))
		out[i] = complex(float32(re)/2048, float32(im)/2048)
	}
	return out
}

func looksSignExtended12(b []byte) bool {
	n, ext := 0, 0
	for i := 1; i < len(b); i += 2 {
		h := b[i]
		n++
		if h <= 0x07 || h >= 0xF8 {
			ext++
		}
	}
	return n > 1000 && ext == n
}

func (p *plutoSource) askbuf(c *iiodConn, size int) error {
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	_, err := fmt.Fprintf(c.conn, "READBUF %s %d\r\n", plutoRx, size)
	return err
}

func (p *plutoSource) recvbuf(c *iiodConn, buf []byte) (int, error) {
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	defer c.conn.SetDeadline(time.Time{})
	got := 0
	mask := true
	for got < len(buf) {
		v, err := c.readInt()
		if err != nil {
			return got, err
		}
		if v < 0 {
			return got, errno("READBUF", v)
		}
		if v == 0 {
			break
		}
		if mask {
			if _, err := c.r.ReadString('\n'); err != nil {
				return got, err
			}
			mask = false
		}
		if got+v > len(buf) {
			return got, fmt.Errorf("pluto: READBUF が頼んだより多く返した（%d > %d）", got+v, len(buf))
		}
		if _, err := io.ReadFull(c.r, buf[got:got+v]); err != nil {
			return got, err
		}
		got += v
	}
	return got - got%p.sf.bytes(), nil
}

func (p *plutoSource) LostSec() float64 {
	p.dropMu.Lock()
	defer p.dropMu.Unlock()
	if p.loss == nil {
		return 0
	}
	return p.loss.lostSec()
}

func (p *plutoSource) SampleRate() float64 { return p.fs }
func (p *plutoSource) Lossy() bool         { return true }
func (p *plutoSource) Len() int64          { return 0 }

func (p *plutoSource) Describe() string {
	t, _ := p.feed.current()
	p.dropMu.Lock()
	g := p.gain
	p.dropMu.Unlock()
	via := "ネットワーク"
	if p.usb {
		via = "USB 直結"
	}
	corr := ""
	if p.ppm != 0 {
		corr = fmt.Sprintf("、基準の補正 %+.1f ppm", p.ppm)
	}
	return fmt.Sprintf("%s（PlutoSDR / iiod・%s、%s、%.3f MS/s、中心 %.4f MHz、利得 %s%s）", p.spec, via, p.sf, p.fs/1e6, t.CenterHz/1e6, g, corr)
}

func (p *plutoSource) Read(n int) ([]complex64, error) {
	if n <= 0 {
		return nil, nil
	}
	if len(p.pend) == 0 {
		select {
		case b := <-p.q:
			p.pend = b
		case err := <-p.errc:
			select {
			case p.errc <- err:
			default:
			}
			return nil, err
		case <-time.After(recvTimeout):
			return nil, nil
		}
	}
	if n > len(p.pend) {
		n = len(p.pend)
	}
	out := p.pend[:n]
	p.pend = p.pend[n:]
	return out, nil
}

func (p *plutoSource) Drops() int64 {
	p.dropMu.Lock()
	defer p.dropMu.Unlock()
	return p.drops
}

func (p *plutoSource) SetFreq(hz float64) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if p.closed {
		return errClosedPluto
	}
	if hz <= 0 {
		return errors.New("pluto: 周波数は正の値で")
	}
	if err := p.ctl.writeAttr(plutoPhy, "OUTPUT", "altvoltage0", "frequency", strconv.FormatInt(int64(math.Round(hz)), 10)); err != nil {
		return err
	}
	p.feed.push(Tuning{CenterHz: hz, VfoHz: hz, Rate: p.fs})
	return nil
}

func (p *plutoSource) SetGain(db float64, agc bool) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if p.closed {
		return errClosedPluto
	}
	if agc {
		if err := p.ctl.writeAttr(plutoPhy, "INPUT", "voltage0", "gain_control_mode", "slow_attack"); err != nil {
			return err
		}
		p.setGainText("AGC")
		return nil
	}
	if err := p.ctl.writeAttr(plutoPhy, "INPUT", "voltage0", "gain_control_mode", "manual"); err != nil {
		return err
	}
	if err := p.ctl.writeAttr(plutoPhy, "INPUT", "voltage0", "hardwaregain", strconv.FormatFloat(math.Round(db), 'f', 0, 64)); err != nil {
		return err
	}
	p.setGainText(fmt.Sprintf("%.0f dB", math.Round(db)))
	return nil
}

func (p *plutoSource) setGainText(g string) {
	p.dropMu.Lock()
	p.gain = g
	p.dropMu.Unlock()
}

func (p *plutoSource) Gain() (string, error) {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if p.closed {
		return "", errClosedPluto
	}
	return p.ctl.readAttr(plutoPhy, "INPUT", "voltage0", "hardwaregain")
}

func (p *plutoSource) Tune() <-chan Tuning { return p.feed.ch }

func (p *plutoSource) CenterHz() (float64, bool) {
	t, ok := p.feed.current()
	return t.CenterHz, ok
}

var errClosedPluto = errors.New("pluto: もう閉じた")

func (p *plutoSource) Close() error {
	p.once.Do(func() {
		p.opMu.Lock()
		defer p.opMu.Unlock()
		p.closed = true
		close(p.stop)
		p.feed.close()
		clean := false
		if p.done != nil {
			select {
			case <-p.done:
				clean = true
			case <-time.After(2 * time.Second):
			}
		}
		if clean {
			p.data.mu.Lock()
			_, _ = p.data.cmd("CLOSE "+plutoRx, nil)
			p.data.mu.Unlock()
		}
		_ = p.data.conn.Close()
		if !clean && p.done != nil {
			select {
			case <-p.done:
			case <-time.After(3 * time.Second):
			}
		}
		_ = p.ctl.close()
		if p.devOff != nil {
			p.devOff()
		}
	})
	return nil
}

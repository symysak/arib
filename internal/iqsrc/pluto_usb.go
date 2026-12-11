//go:build plutousb

package iqsrc

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/gousb"
)


const (
	plutoVID         = 0x0456
	plutoPID         = 0xb673
	iioReqResetPipes = 0
	iioReqOpenPipe   = 1
	iioReqClosePipe  = 2
)

func init() { plutoUSBOpen = openPlutoUSB }

var (
	usbOnce     sync.Once
	usbCtx      *gousb.Context
	usbMu       sync.Mutex
	openSerials = map[string]bool{}
)

func sharedUSB() *gousb.Context {
	usbOnce.Do(func() { usbCtx = gousb.NewContext() })
	return usbCtx
}

const (
	usbStreamSize  = 64 << 10
	usbStreamCount = 64
)

type usbPipe struct {
	dev *gousb.Device
	in  *gousb.InEndpoint
	out *gousb.OutEndpoint
	stream   *gousb.ReadStream
	rmu      sync.Mutex
	mu       sync.Mutex
	deadline time.Time
	closed   chan struct{}
	once     sync.Once
	closeFn  func()
}

func (u *usbPipe) ctx() (context.Context, context.CancelFunc) {
	u.mu.Lock()
	d := u.deadline
	u.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	if !d.IsZero() {
		ctx, cancel = context.WithDeadline(context.Background(), d)
	}
	go func() {
		select {
		case <-u.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

func (u *usbPipe) Read(p []byte) (int, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	if u.stream != nil {
		u.rmu.Lock()
		defer u.rmu.Unlock()
		return u.stream.ReadContext(ctx, p)
	}
	n, err := u.in.ReadContext(ctx, p)
	if err != nil && n > 0 {
		err = nil
	}
	return n, err
}

func (u *usbPipe) Write(p []byte) (int, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	return u.out.WriteContext(ctx, p)
}

func (u *usbPipe) SetDeadline(t time.Time) error {
	u.mu.Lock()
	u.deadline = t
	u.mu.Unlock()
	return nil
}

func (u *usbPipe) Close() error {
	u.once.Do(func() {
		close(u.closed)
		if u.stream != nil && u.rmu.TryLock() {
			_ = u.stream.Close()
			for i := 0; i <= usbStreamCount; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				if _, err := u.stream.ReadContext(ctx, make([]byte, usbStreamSize)); err != nil {
					break
				}
			}
			u.rmu.Unlock()
		}
		if u.closeFn != nil {
			u.closeFn()
		}
	})
	return nil
}

func openPlutoUSB(serial string) (ctl, data iiodLink, closeDev func(), err error) {
	uctx := sharedUSB()
	usbMu.Lock()
	defer usbMu.Unlock()
	devs, err := uctx.OpenDevices(func(d *gousb.DeviceDesc) bool {
		return d.Vendor == plutoVID && d.Product == plutoPID
	})
	if err != nil && len(devs) == 0 {
		return nil, nil, nil, fmt.Errorf("pluto: USB の機器を開けない: %w", err)
	}
	var dev *gousb.Device
	var devSN string
	busy := false
	for _, d := range devs {
		if dev == nil {
			sn, _ := d.SerialNumber()
			if serial == "" || strings.EqualFold(sn, serial) {
				if openSerials[sn] {
					busy = true
				} else {
					dev, devSN = d, sn
					continue
				}
			}
		}
		d.Close()
	}
	if dev == nil {
		if busy {
			return nil, nil, nil, errors.New("pluto: その Pluto はこのプログラムの中で既に開いている")
		}
		if serial != "" {
			return nil, nil, nil, fmt.Errorf("pluto: 番号 %s の Pluto（USB %04x:%04x）が無い", serial, plutoVID, plutoPID)
		}
		return nil, nil, nil, fmt.Errorf("pluto: Pluto（USB %04x:%04x）が無い", plutoVID, plutoPID)
	}
	fail := func(e error) (iiodLink, iiodLink, func(), error) {
		dev.Close()
		return nil, nil, nil, e
	}
	cfgNum, err := dev.ActiveConfigNum()
	if err != nil {
		return fail(fmt.Errorf("pluto: 構成を読めない: %w", err))
	}
	cdesc, ok := dev.Desc.Configs[cfgNum]
	if !ok {
		return fail(errors.New("pluto: 構成の記述子が無い"))
	}
	ifNum := -1
	var alt gousb.InterfaceSetting
	for _, it := range cdesc.Interfaces {
		if len(it.AltSettings) == 0 {
			continue
		}
		name, _ := dev.InterfaceDescription(cfgNum, it.Number, 0)
		if name == "IIO" {
			ifNum, alt = it.Number, it.AltSettings[0]
			break
		}
	}
	if ifNum < 0 {
		return fail(errors.New("pluto: USB に IIO のインタフェースが無い（ファームが古い？）"))
	}
	var ins, outs []int
	for addr, ep := range alt.Endpoints {
		_ = addr
		if ep.Direction == gousb.EndpointDirectionIn {
			ins = append(ins, ep.Number)
		} else {
			outs = append(outs, ep.Number)
		}
	}
	sort.Ints(ins)
	sort.Ints(outs)
	if len(ins) < 2 || len(outs) < 2 {
		return fail(fmt.Errorf("pluto: IIO のインタフェースの端点が足りない（IN %v OUT %v）", ins, outs))
	}
	cfg, err := dev.Config(cfgNum)
	if err != nil {
		return fail(fmt.Errorf("pluto: 構成を使えない: %w", err))
	}
	intf, err := cfg.Interface(ifNum, 0)
	if err != nil {
		cfg.Close()
		return fail(fmt.Errorf("pluto: IIO のインタフェースを掴めない: %w", err))
	}
	ctrl := func(req uint8, val uint16) error {
		_, err := dev.Control(gousb.ControlOut|gousb.ControlVendor|gousb.ControlInterface, req, val, uint16(ifNum), nil)
		return err
	}
	release := func() {
		_ = ctrl(iioReqResetPipes, 0)
		intf.Close()
		cfg.Close()
		dev.Close()
		usbMu.Lock()
		delete(openSerials, devSN)
		usbMu.Unlock()
	}
	if err := ctrl(iioReqResetPipes, 0); err != nil {
		release()
		return nil, nil, nil, fmt.Errorf("pluto: パイプを閉じられない: %w", err)
	}
	time.Sleep(500 * time.Millisecond)
	pipes := make([]*usbPipe, 2)
	for k := 0; k < 2; k++ {
		if err := ctrl(iioReqOpenPipe, uint16(k)); err != nil {
			release()
			return nil, nil, nil, fmt.Errorf("pluto: パイプ %d を開けない: %w", k, err)
		}
		in, err := intf.InEndpoint(ins[k])
		if err == nil {
			var out *gousb.OutEndpoint
			out, err = intf.OutEndpoint(outs[k])
			pipes[k] = &usbPipe{in: in, out: out, dev: dev, closed: make(chan struct{})}
			if err == nil && k == 1 {
				pipes[k].stream, err = in.NewStream(usbStreamSize, usbStreamCount)
			}
		}
		if err != nil {
			release()
			return nil, nil, nil, fmt.Errorf("pluto: パイプ %d の端点: %w", k, err)
		}
	}
	openSerials[devSN] = true
	var once sync.Once
	closeDev = func() { once.Do(release) }
	return pipes[0], pipes[1], closeDev, nil
}

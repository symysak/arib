package main


import (
	"context"
	"net/http"

	omncli "github.com/symysak/arib/internal/omn/cli"
	omn "github.com/symysak/arib/internal/omn/server"
	"github.com/symysak/arib/internal/rx"
)

func init() {
	register(&System{Name: "omn", Dir: omn.System, Label: "omn", Family: OmnFamily, Plain: true,
		Codec: "AMBE+ 4000/2400", Live: omncli.Live, New: newOmn})
}

const OmnFamily = "omn（DSTBC）"

type omnMon struct{ m *omn.Monitor }

func (t *omnMon) Handler() http.Handler         { return t.m.Handler() }
func (t *omnMon) Run(ctx context.Context) error { return t.m.Run(ctx) }
func (t *omnMon) Engine() rx.Stations           { return engineStations(t.m.Engine()) }
func (t *omnMon) Evidence() Evidence            { return Evidence{} }

func newOmn(e Env) (Monitor, error) {
	ec := e.Live.Engine(e.Plan)
	ec.Open, ec.LogDir, ec.LogOut, ec.Inputs = e.Open, e.LogDir, e.LogOut, nil
	return &omnMon{m: omn.NewMonitor(omn.Config{Engine: ec, AudioTap: audioTap(e)})}, nil
}

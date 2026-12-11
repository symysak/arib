package main


import (
	"context"
	"net/http"

	"github.com/symysak/arib/internal/rx"
	std28cli "github.com/symysak/arib/internal/std-28/cli"
	std28 "github.com/symysak/arib/internal/std-28/server"
)

func init() {
	register(&System{Name: "28", Dir: std28.System, Label: "RCR STD-28（PHS・自営用）", Family: STD28Family, Plain: true, Codec: "G.726",
		Live: std28cli.Live, New: newSTD28})
}

const STD28Family = "RCR STD-28（PHS）"

type std28Mon struct{ m *std28.Monitor }

func (t *std28Mon) Handler() http.Handler         { return t.m.Handler() }
func (t *std28Mon) Run(ctx context.Context) error { return t.m.Run(ctx) }
func (t *std28Mon) Engine() rx.Stations           { return engineStations(t.m.Engine()) }
func (t *std28Mon) Evidence() Evidence            { return Evidence{} }

func newSTD28(e Env) (Monitor, error) {
	ec := e.Live.Engine(e.Plan)
	ec.Open, ec.LogDir, ec.LogOut, ec.Inputs = e.Open, e.LogDir, e.LogOut, nil
	ec.PreS = 1
	return &std28Mon{m: std28.NewMonitor(std28.Config{Engine: ec, AudioTap: audioTap(e)})}, nil
}

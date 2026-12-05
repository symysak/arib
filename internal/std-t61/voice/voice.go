package voice

import (
	"sync"

	"github.com/symysak/arib/internal/voice"
)

const (
	TCH voice.Channel = "TCH"
	TCH1 voice.Channel = "TCH1"
	TCH2 voice.Channel = "TCH2"
)

var (
	format2Mu    sync.RWMutex
	format2Names = map[string]bool{}
)

func TakeFormat2(name string) {
	format2Mu.Lock()
	defer format2Mu.Unlock()
	format2Names[name] = true
}

func TakesFormat2(name string) bool {
	format2Mu.RLock()
	defer format2Mu.RUnlock()
	return format2Names[name]
}

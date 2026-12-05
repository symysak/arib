package scodec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/symysak/arib/internal/vocoder/g7221"
)


const sepDecoder = "g7221_sep_decode"

func SepDecodeAvailable() error {
	_, err := g7221.Find(sepDecoder)
	return err
}

func SepDecode(frames [][]uint8) ([]float32, error) {
	return g7221.DecodeWith(sepDecoder, []string{"STDT86_SCODEC=1"}, frames)
}

func AdaptiveMultiplexFrames(frames [][]uint8) ([][]uint8, error) {
	if len(frames) == 0 {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "std-t86-g7221-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	muxPath := filepath.Join(dir, "mux.txt")

	if _, err := g7221.DecodeWith(sepDecoder,
		[]string{"STDT86_SCODEC=2", "STDT86_MUX_OUT=" + muxPath}, frames); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(muxPath)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != len(frames) {
		return nil, fmt.Errorf("適応多重化の出力フレーム数が不正: %d != %d",
			len(lines), len(frames))
	}
	mi := make([][]uint8, len(lines))
	for i, ln := range lines {
		ln = strings.TrimRight(ln, "\r")
		if len(ln) != g7221.BitsPerFrame16k {
			return nil, fmt.Errorf("適応多重化の出力長が不正: フレーム %d は %d bit（%d 必要）",
				i, len(ln), g7221.BitsPerFrame16k)
		}
		bits := make([]uint8, g7221.BitsPerFrame16k)
		for k := 0; k < g7221.BitsPerFrame16k; k++ {
			switch ln[k] {
			case '0':
				bits[k] = 0
			case '1':
				bits[k] = 1
			default:
				return nil, fmt.Errorf("適応多重化の出力に 0/1 以外の文字: フレーム %d 位置 %d (%q)",
					i, k, string(ln[k]))
			}
		}
		mi[i] = bits
	}
	return mi, nil
}

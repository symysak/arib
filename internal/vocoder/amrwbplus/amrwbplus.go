package amrwbplus

import (
	"encoding/binary"
	"fmt"
	"github.com/symysak/arib/internal/extbin"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	FramesPerSuperframe = 4
	OutputRate = 16000
)

type Format struct {
	FrameType int
	ISFIndex int
	FrameBytes int
}

type Frame struct {
	Payload []byte
	TFI int
	Lost bool
}

func RawStream(f Format, superframes [][]Frame) (raw []byte, fer []int) {
	for _, sf := range superframes {
		for _, fr := range sf {
			raw = append(raw, byte(f.FrameType&0x7F))
			raw = append(raw, byte(fr.TFI<<6)|byte(f.ISFIndex&0x1F))
			p := fr.Payload
			if len(p) < f.FrameBytes {
				p = append(append([]byte{}, p...), make([]byte, f.FrameBytes-len(p))...)
			}
			raw = append(raw, p[:f.FrameBytes]...)
			if fr.Lost {
				fer = append(fer, 1)
			} else {
				fer = append(fer, 0)
			}
		}
	}
	return raw, fer
}

var spec = extbin.Spec{
	Name:   "amrwbp_decoder",
	EnvVar: "STDT115_AMRWBP_DIR",
	Dir:    "amrwbplus",
	Hint:   "bash build_amrwbplus.sh / pwsh build_amrwbplus.ps1 を実行してください",
}

func binaryPath() (string, error) { return spec.Find() }

func Available() bool {
	_, err := binaryPath()
	return err == nil
}

func Decode(f Format, superframes [][]Frame) ([]int16, error) {
	if len(superframes) == 0 {
		return nil, nil
	}
	bin, err := binaryPath()
	if err != nil {
		return nil, err
	}
	raw, fer := RawStream(f, superframes)

	dir, err := os.MkdirTemp("", "amrwbp")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in.wbp")
	ferPath := filepath.Join(dir, "fer.txt")
	outPath := filepath.Join(dir, "out.wav")
	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return nil, err
	}
	var sb strings.Builder
	for _, v := range fer {
		sb.WriteString(strconv.Itoa(v))
		sb.WriteByte('\n')
	}
	if err := os.WriteFile(ferPath, []byte(sb.String()), 0o600); err != nil {
		return nil, err
	}

	cmd := exec.Command(bin,
		"-ff", "raw",
		"-fs", strconv.Itoa(OutputRate),
		"-mono",
		"-limiter",
		"-if", inPath,
		"-of", outPath,
		"-fer", ferPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("amrwbp_decoder 失敗: %v: %s", err, truncate(out, 400))
	}
	return readMonoWav(outPath)
}

func truncate(b []byte, n int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func readMonoWav(path string) ([]int16, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s: RIFF/WAVE ではない", path)
	}
	pos := 12
	channels, bits := 1, 16
	for pos+8 <= len(b) {
		id := string(b[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		body := pos + 8
		switch id {
		case "fmt ":
			if body+16 <= len(b) {
				channels = int(binary.LittleEndian.Uint16(b[body+2 : body+4]))
				bits = int(binary.LittleEndian.Uint16(b[body+14 : body+16]))
			}
		case "data":
			end := body + size
			if size <= 0 || end > len(b) {
				end = len(b)
			}
			if bits != 16 {
				return nil, fmt.Errorf("%s: %dbit は未対応", path, bits)
			}
			n := (end - body) / 2
			all := make([]int16, n)
			for i := 0; i < n; i++ {
				all[i] = int16(binary.LittleEndian.Uint16(b[body+2*i:]))
			}
			if channels <= 1 {
				return all, nil
			}
			out := make([]int16, 0, n/channels)
			for i := 0; i+channels <= n; i += channels {
				out = append(out, all[i])
			}
			return out, nil
		}
		pos = body + size
		if size%2 == 1 {
			pos++
		}
	}
	return nil, fmt.Errorf("%s: data チャンクが無い", path)
}

func RMS(pcm []int16) float64 {
	if len(pcm) == 0 {
		return 0
	}
	var s float64
	for _, v := range pcm {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(pcm)))
}

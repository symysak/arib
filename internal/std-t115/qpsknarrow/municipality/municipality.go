package municipality

import "github.com/symysak/arib/internal/citycodes"


type Info struct {
	Scramble int
	Code int
	Name string
	Known bool
}

func CodeFromScramble(scramble int) (code int, ok bool) {
	if scramble <= 0 || scramble > 0xFFFF {
		return 0, false
	}
	for k := 0; k < 8; k++ {
		code |= (scramble >> (15 - k) & 1) << (2 * k)
		code |= (scramble >> k & 1) << (2*k + 1)
	}
	return code, true
}

func ScrambleFromCode(code int) (scramble int, ok bool) {
	if code <= 0 || code > 0xFFFF {
		return 0, false
	}
	for k := 0; k < 8; k++ {
		scramble |= (code >> (2 * k) & 1) << (15 - k)
		scramble |= (code >> (2*k + 1) & 1) << k
	}
	return scramble, true
}

func FromScramble(scramble int) Info {
	info := Info{Scramble: scramble}
	if scramble == 0 {
		return info
	}
	code, ok := CodeFromScramble(scramble)
	if !ok {
		return info
	}
	info.Code = code
	if name, found := citycodes.Name(code); found {
		info.Name = name
	}
	info.Known = true
	return info
}

func (i Info) Label() string {
	switch {
	case !i.Known:
		return "未判明"
	case i.Name == "":
		return "コード " + itoa(i.Code) + "（名称未登録）"
	default:
		return i.Name
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [8]byte
	n := len(b)
	for v > 0 {
		n--
		b[n] = byte('0' + v%10)
		v /= 10
	}
	return string(b[n:])
}

package l1

import "math"

const (
	Spacing = 300e3
)

const (
	PrivateControl1 = 12
	PrivateControl2 = 18
)

func CarrierHz(n int) float64 {
	switch {
	case n >= 1 && n <= 82:
		return 1895.150e6 + float64(n-1)*Spacing
	case n >= 221 && n <= 255:
		return 1884.650e6 + float64(n-221)*Spacing
	}
	return 0
}

func CarrierOf(hz float64) int {
	k := math.Round((hz - 1895.150e6) / Spacing)
	n := int(k) + 1
	if n < 1 {
		n = int(math.Round((hz-1884.650e6)/Spacing)) + 221
	}
	if f := CarrierHz(n); f != 0 && math.Abs(f-hz) <= 50e3 {
		return n
	}
	return 0
}

func CarrierUse(n int) string {
	switch {
	case n == PrivateControl1 || n == PrivateControl2:
		return "自営用制御用"
	case n == 4 || n == 7 || n == 9:
		return "子機間直接通話（特定グループ内）・自営用通信用"
	case n >= 1 && n <= 10:
		return "自営用・子機間直接通話用・公衆共用通信用"
	case n >= 251 && n <= 255, n >= 11 && n <= 37:
		return "自営用・公衆共用通信用"
	case n >= 221 && n <= 250, n >= 38 && n <= 82:
		return "屋外公衆用"
	}
	return ""
}

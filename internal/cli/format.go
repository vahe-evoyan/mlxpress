package cli

import (
	"fmt"
	"time"

	"mlxpress/internal/engine"
)

func fmtBytes(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0f kB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d B", n)
}

func fmtCount(n int) string {
	switch {
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func pct(a, b int64) string {
	if b <= 0 {
		return "?"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(min(a, b))/float64(b))
}

func eta(left int64, speed float64) string {
	if speed <= 0 || left <= 0 {
		return "--"
	}
	d := time.Duration(float64(left)/speed) * time.Second
	if d > time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func dateOnly(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func bitsStr(b int) string {
	if b == 0 {
		return "-"
	}
	return fmt.Sprintf("%d-bit", b)
}

func ctxStr(c int) string {
	if c == 0 {
		return "-"
	}
	if c > engine.MaxContext {
		return fmt.Sprintf("%d (OpenCode limit capped at %d)", c, engine.MaxContext)
	}
	return fmt.Sprint(c)
}

package main

import "testing"

func TestFmtBytes(t *testing.T) {
	cases := map[int64]string{
		0:              "0 B",
		999:            "999 B",
		1000:           "1 kB",
		999_499:        "999 kB",
		1_000_000:      "1 MB",
		999_000_000:    "999 MB",
		1_000_000_000:  "1.0 GB",
		51_539_607_552: "51.5 GB",
	}
	for in, want := range cases {
		if got := fmtBytes(in); got != want {
			t.Errorf("fmtBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFmtCount(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1.0k", 12_345: "12.3k", 1_000_000: "1.0M", 2_500_000: "2.5M"}
	for in, want := range cases {
		if got := fmtCount(in); got != want {
			t.Errorf("fmtCount(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestPct(t *testing.T) {
	cases := []struct {
		a, b int64
		want string
	}{
		{0, 0, "?"},
		{5, -1, "?"},
		{0, 100, "0%"},
		{50, 100, "50%"},
		{100, 100, "100%"},
		{150, 100, "100%"}, // never above 100
	}
	for _, c := range cases {
		if got := pct(c.a, c.b); got != c.want {
			t.Errorf("pct(%d, %d) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestEta(t *testing.T) {
	cases := []struct {
		left  int64
		speed float64
		want  string
	}{
		{100, 0, "--"},
		{0, 10, "--"},
		{-5, 10, "--"},
		{90, 1, "1m30s"},
		{3600, 1, "60m00s"}, // exactly one hour still shows minutes
		{3660, 1, "1h01m"},
		{7200, 2, "60m00s"},
	}
	for _, c := range cases {
		if got := eta(c.left, c.speed); got != c.want {
			t.Errorf("eta(%d, %v) = %q, want %q", c.left, c.speed, got, c.want)
		}
	}
}

func TestSmallFormatters(t *testing.T) {
	if got := dateOnly("2026-12-20T10:11:12.000Z"); got != "2026-12-20" {
		t.Errorf("dateOnly = %q", got)
	}
	if got := dateOnly("2026"); got != "2026" {
		t.Errorf("dateOnly short = %q", got)
	}
	if got := orDash(""); got != "-" {
		t.Errorf("orDash empty = %q", got)
	}
	if got := orDash("x"); got != "x" {
		t.Errorf("orDash = %q", got)
	}
	if got := bitsStr(0); got != "-" {
		t.Errorf("bitsStr(0) = %q", got)
	}
	if got := bitsStr(4); got != "4-bit" {
		t.Errorf("bitsStr(4) = %q", got)
	}
	if got := ctxStr(0); got != "-" {
		t.Errorf("ctxStr(0) = %q", got)
	}
	if got := ctxStr(maxContext); got != "131072" {
		t.Errorf("ctxStr(max) = %q", got)
	}
	if got := ctxStr(maxContext + 1); got != "131073 (OpenCode limit capped at 131072)" {
		t.Errorf("ctxStr(max+1) = %q", got)
	}
}

func TestFitFor(t *testing.T) {
	const ram = 100
	cases := []struct {
		size, ram int64
		want      string
	}{
		{0, ram, "unknown"},
		{10, 0, "unknown"},
		{60, ram, "ok"}, // exactly 0.6 is still ok
		{61, ram, "tight"},
		{85, ram, "tight"}, // exactly 0.85 is still tight
		{86, ram, "no"},
	}
	for _, c := range cases {
		if got := fitFor(c.size, c.ram); got != c.want {
			t.Errorf("fitFor(%d, %d) = %q, want %q", c.size, c.ram, got, c.want)
		}
	}
}

func TestTruncPad(t *testing.T) {
	if got := trunc("hello", 10); got != "hello" {
		t.Errorf("trunc fits = %q", got)
	}
	if got := trunc("hello", 5); got != "hello" {
		t.Errorf("trunc exact = %q", got)
	}
	if got := trunc("hello world", 6); got != "hello…" {
		t.Errorf("trunc = %q", got)
	}
	if got := trunc("hello", 1); got != "hello" {
		t.Errorf("trunc n<=1 = %q", got)
	}
	if got := pad("ab", 4); got != "ab  " {
		t.Errorf("pad = %q", got)
	}
	if got := pad("abcdef", 4); got != "abc…" {
		t.Errorf("pad truncates = %q", got)
	}
}

func TestWindow(t *testing.T) {
	cases := []struct{ cursor, n, height, start, end int }{
		{0, 3, 10, 0, 3},    // fewer rows than height
		{0, 20, 5, 0, 5},    // top of a long list
		{4, 20, 5, 0, 5},    // last visible row
		{5, 20, 5, 1, 6},    // scrolls by one
		{19, 20, 5, 15, 20}, // bottom
	}
	for _, c := range cases {
		s, e := window(c.cursor, c.n, c.height)
		if s != c.start || e != c.end {
			t.Errorf("window(%d, %d, %d) = (%d, %d), want (%d, %d)", c.cursor, c.n, c.height, s, e, c.start, c.end)
		}
	}
}

func TestTailBuf(t *testing.T) {
	var b tailBuf
	if got := b.LastLine(); got != "" {
		t.Errorf("empty LastLine = %q", got)
	}
	_, _ = b.Write([]byte("first\n 10%|█ \r 55%|█████ \r\n\n"))
	if got := b.LastLine(); got != "55%|█████" {
		t.Errorf("LastLine = %q", got)
	}
	big := make([]byte, 10_000)
	for i := range big {
		big[i] = 'x'
	}
	_, _ = b.Write(big)
	if len(b.b) != 8192 {
		t.Errorf("buffer kept %d bytes, want 8192", len(b.b))
	}
	b.Reset()
	if got := b.LastLine(); got != "" {
		t.Errorf("LastLine after Reset = %q", got)
	}
}

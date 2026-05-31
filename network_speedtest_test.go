package main

import (
	"bytes"
	"sync/atomic"
	"testing"
)

func TestParseCFColo(t *testing.T) {
	cases := []struct {
		name string
		ray  string
		want string
	}{
		{"uppercase colo", "8e1f0a2b3c4d5e6f-FRA", "FRA"},
		{"lowercase normalized", "8e1f0a2b3c4d5e6f-ams", "AMS"},
		{"with surrounding space", "  abc123-LHR  ", "LHR"},
		{"empty", "", ""},
		{"no dash", "8e1f0a2b3c4d5e6f", ""},
		{"trailing dash only", "8e1f0a2b3c4d5e6f-", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseCFColo(c.ray); got != c.want {
				t.Errorf("parseCFColo(%q) = %q, want %q", c.ray, got, c.want)
			}
		})
	}
}

// countingReader must credit every byte read through it exactly once.
func TestCountingReader(t *testing.T) {
	var counter atomic.Int64
	data := make([]byte, 4096)
	cr := &countingReader{r: bytes.NewReader(data), counter: &counter}

	buf := make([]byte, 512)
	total := 0
	for {
		n, err := cr.Read(buf)
		total += n
		if err != nil {
			break
		}
	}

	if total != len(data) {
		t.Fatalf("read %d bytes, want %d", total, len(data))
	}
	if got := counter.Load(); got != int64(len(data)) {
		t.Errorf("counter = %d, want %d", got, len(data))
	}
}

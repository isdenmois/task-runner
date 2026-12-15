package runner

import (
	"testing"
	"time"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0ms"},
		{850 * time.Millisecond, "850ms"},
		{999 * time.Millisecond, "999ms"},
		{time.Second, "1.00s"},
		{1234 * time.Millisecond, "1.23s"},
		{59999 * time.Millisecond, "60.00s"},
		{60 * time.Second, "1m 0.0s"},
		{62*time.Second + 340*time.Millisecond, "1m 2.3s"},
	}
	for _, tt := range tests {
		if got := FormatDuration(tt.d); got != tt.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestFormatElapsedLineSuccess(t *testing.T) {
	got := FormatElapsedLine("rt", "test", 0, 1234*time.Millisecond)
	want := "rt: test finished in 1.23s"
	if got != want {
		t.Errorf("FormatElapsedLine = %q, want %q", got, want)
	}
}

func TestFormatElapsedLineFailure(t *testing.T) {
	got := FormatElapsedLine("r", "build", 2, 850*time.Millisecond)
	want := "r: build failed (exit 2) in 850ms"
	if got != want {
		t.Errorf("FormatElapsedLine = %q, want %q", got, want)
	}
}

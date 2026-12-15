package runner

import (
	"fmt"
	"time"
)

func FormatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%dm %.1fs", int(d/time.Minute), (d % time.Minute).Seconds())
}

func FormatElapsedLine(invoked, label string, exitCode int, d time.Duration) string {
	if exitCode == 0 {
		return fmt.Sprintf("%s: %s finished in %s", invoked, label, FormatDuration(d))
	}
	return fmt.Sprintf("%s: %s failed (exit %d) in %s", invoked, label, exitCode, FormatDuration(d))
}

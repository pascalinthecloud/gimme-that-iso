// Package format renders sizes, speeds and durations for people.
package format

import (
	"fmt"
	"time"
)

// Bytes renders a size using binary multiples, such as "1.50 GB".
func Bytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value, unit := float64(n)/1024, 0
	const units = "KMGTPE"
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.2f %cB", value, units[unit])
}

// Speed renders the average transfer rate, or "-" if it is unknown.
func Speed(n int64, d time.Duration) string {
	if n <= 0 || d <= 0 {
		return "-"
	}
	return Bytes(int64(float64(n)/d.Seconds())) + "/s"
}

// Duration renders d with a resolution of one second, such as "1m5s".
func Duration(d time.Duration) string {
	return d.Round(time.Second).String()
}

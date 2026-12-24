package format

import (
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	for _, tt := range []struct{ got, want string }{
		{Bytes(0), "0 B"},
		{Bytes(1023), "1023 B"},
		{Bytes(1536), "1.50 KB"},
		{Bytes(5 << 30), "5.00 GB"},
		{Speed(10<<20, 2*time.Second), "5.00 MB/s"},
		{Speed(1, 0), "-"},
		{Duration(3725 * time.Second), "1h2m5s"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

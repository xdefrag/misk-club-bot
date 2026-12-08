package bot

import "testing"

func TestStopPollRetryDelayBounds(t *testing.T) {
	tests := []struct {
		attempts int64
		want     int64
	}{
		{attempts: 0, want: 30},
		{attempts: 1, want: 30},
		{attempts: 2, want: 60},
		{attempts: 3, want: 120},
		{attempts: 7, want: 1920},
		{attempts: 8, want: 3600},
		{attempts: 100, want: 3600},
	}
	for _, tt := range tests {
		if got := stopPollRetryDelay(tt.attempts); got != tt.want {
			t.Errorf("stopPollRetryDelay(%d) = %d, want %d", tt.attempts, got, tt.want)
		}
	}
}

//go:build !windows

package bots

import (
	"context"
	"testing"
	"time"
)

func TestRunCheckTimesOut(t *testing.T) {
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if got := runCheck(short, t.TempDir(), "sleep 5"); got.verdict != checkFailed {
		t.Fatalf("timed out check = %+v", got)
	}
}

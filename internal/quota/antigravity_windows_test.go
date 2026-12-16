//go:build windows

package quota

import (
	"context"
	"testing"

	"github.com/lichdotdev/lich/internal/winexec/winexectest"
)

func TestAgyCommandHidesConsoleWindow(t *testing.T) {
	winexectest.AssertHidden(t, agyCommand(context.Background(), `C:\Users\me\bin\agy.exe`, "--version"))
}

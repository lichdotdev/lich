//go:build !linux

package browser

import "context"

// lockStore has no store to lock where none is kept (keepsStores).
func lockStore(context.Context, string) (unlock func(), err error) { return nil, errNoStores }

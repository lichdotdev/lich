// Package testexec writes the executables tests run. It is not in internal/ so
// native/, a module of its own, can use it too.
package testexec

import (
	"os"
	"syscall"
)

// WriteFile is os.WriteFile for a file the test then runs. Holding ForkLock
// keeps a parallel test's fork from inheriting the descriptor still open for
// writing, which fails the exec with "text file busy" (golang/go#22315).
func WriteFile(name string, data []byte, perm os.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(name, data, perm)
}

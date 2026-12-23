//go:build !linux

package terminal

func ownScope(argv, _ []string) []string { return argv }

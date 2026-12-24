//go:build !darwin

package main

import "context"

// machineLoad is told on macOS alone, whose stalls nobody here can reproduce.
func machineLoad(context.Context) string { return "" }

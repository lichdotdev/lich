//go:build !windows

package winexec

import "os/exec"

func setBatchCmdLine(*exec.Cmd, string, []string) {}

package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/neovim/go-client/nvim"
)

func TestChildCommandBuildersPreserveFields(t *testing.T) {
	dir := filepath.Join("tmp", "proj")

	lspInstall := lspInstallCommand(dir, []string{"go", "install", "pkg@latest"})
	if lspInstall.Dir != dir {
		t.Errorf("lspInstallCommand Dir = %q, want %q", lspInstall.Dir, dir)
	}
	if !slices.Equal(lspInstall.Args, []string{"go", "install", "pkg@latest"}) {
		t.Errorf("lspInstallCommand Args = %q", lspInstall.Args)
	}
	wantGobin := "GOBIN=" + filepath.Join(dir, "bin")
	if !slices.Contains(lspInstall.Env, wantGobin) {
		t.Errorf("lspInstallCommand Env missing %q", wantGobin)
	}

	vimInstall := vimInstallCommand(dir, []string{"npm", "install", "pkg"})
	if vimInstall.Dir != dir || !slices.Equal(vimInstall.Args, []string{"npm", "install", "pkg"}) {
		t.Errorf("vimInstallCommand Dir=%q Args=%q", vimInstall.Dir, vimInstall.Args)
	}

	vimHeadless := vimHeadlessCommand("echo 1")
	if !slices.Equal(vimHeadless.Args, []string{nvim.BinaryName, "--headless", "--clean", "-c", "echo 1", "-c", "qa!"}) {
		t.Errorf("vimHeadlessCommand Args = %q", vimHeadless.Args)
	}

	vimEmbed := vimEmbedCommand([]string{"--embed", "--clean"})
	if !slices.Equal(vimEmbed.Args, []string{nvim.BinaryName, "--embed", "--clean"}) {
		t.Errorf("vimEmbedCommand Args = %q", vimEmbed.Args)
	}

	lspSrv := lspServerCommand(dir, []string{"PATH=/custom"}, []string{"gopls", "-mode=stdio"})
	if lspSrv.Dir != dir || !slices.Equal(lspSrv.Args, []string{"gopls", "-mode=stdio"}) {
		t.Errorf("lspServerCommand Dir=%q Args=%q", lspSrv.Dir, lspSrv.Args)
	}
	if !slices.Contains(lspSrv.Env, "PATH=/custom") {
		t.Errorf("lspServerCommand Env missing PATH=/custom")
	}
}

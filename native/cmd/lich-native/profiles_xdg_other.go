//go:build !linux && !windows

package main

// xdgProfileProviders are the link-home providers with profiles here: Cursor CLI
// and Kiro CLI keep their logins in the macOS Keychain (internal/xdgprofile).
var xdgProfileProviders = []profileProvider{opencodeProfileProvider, antigravityProfileProvider}

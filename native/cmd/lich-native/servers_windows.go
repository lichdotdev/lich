package main

// serversOff is the catalog key of why this system cannot connect to a
// server: the backend's connect refuses Windows, whose OpenSSH has no
// ControlMaster (internal/servers/askpass_windows.go).
const serversOff = "servers.windowsOff"

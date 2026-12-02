package main

import (
	"encoding/json"
	"flag"
	"image"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	flagServersShot   = flag.String("servers-shot", "", "for -shot, over the servers devbox and gpu-box: menu, add, connecting, failed, trust, password, folders, relocate (Open folder repointing a devbox project), outdated, tab (a devbox project on screen), reconnecting, settings (with staging failed, for -settings servers), stop (gpu-box's Stop confirm), footer (a devbox project with its plan), bell (a devbox session waiting) or noagent (a devbox project with no session, every provider read as missing there)")
	flagServerRuntime = flag.String("server-runtime", "", "for -shot: attach the backend of this runtime file as the server devbox, ready")
)

// shotVersion is the lich version -servers-shot says its servers ran.
const shotVersion = "0.95.0"

// shotQuestions are the questions -servers-shot puts in ssh's mouth.
var shotQuestions = map[string]*api.ServerQuestion{
	"trust":    {ID: "shot", Confirm: true, Prompt: "The authenticity of host '10.0.4.12' can't be established.\nED25519 key fingerprint is SHA256:p2Qx7cW9vR1kZt0yHq3mLs8NfB4eUa6dJo5iGx2TnYw.\nAre you sure you want to continue connecting (yes/no/[fingerprint])? "},
	"password": {ID: "shot", Prompt: "ana@10.0.4.12's password: "},
}

// shotServers is devbox in the state shot draws, and gpu-box disconnected.
func shotServers(shot string) []backend.Server {
	devbox := backend.Server{ID: "devbox", Name: "devbox", Destination: "ana@10.0.4.12", State: api.ServerReady}
	switch shot {
	case "connecting":
		devbox.State, devbox.Received, devbox.Total = api.ServerInstalling, 14<<20, 31<<20
	case "failed":
		devbox.State, devbox.Error = api.ServerFailed, "ssh: connect to host 10.0.4.12 port 22: Connection timed out"
	case "trust", "password":
		devbox.State, devbox.Question = api.ServerConnecting, shotQuestions[shot]
	case "outdated":
		devbox.State, devbox.Version, devbox.Sessions = api.ServerOutdated, "0.94.2", 2
	}
	gpu := backend.Server{ID: "gpu-box", Name: "gpu-box", Destination: "gpu-box", State: api.ServerDisconnected}
	if shot != "settings" && shot != "stop" {
		return []backend.Server{devbox, gpu}
	}
	now := time.Now()
	devbox.Seen = api.ServerSeen{At: now.Add(-25 * time.Minute), Version: shotVersion}
	gpu.Seen = api.ServerSeen{At: now.Add(-2 * time.Hour), Version: shotVersion}
	staging := backend.Server{ID: "staging", Name: "staging", Destination: "deploy@staging.internal", State: api.ServerFailed,
		Error: "ssh: connect to host staging.internal port 22: Connection refused"}
	return []backend.Server{devbox, gpu, staging}
}

// serversShot puts the servers' screens where -servers-shot asks.
func (u *window) serversShot() error {
	shot := *flagServersShot
	if shot == "" && *flagServerRuntime == "" {
		return nil
	}
	u.model.remotes.set(shotServers(shot))
	if *flagServerRuntime != "" {
		rt, err := backend.ReadRuntime(*flagServerRuntime)
		if err != nil {
			return err
		}
		if err := u.addServer("devbox", rt); err != nil {
			return err
		}
	}
	o := &u.servers.open
	switch shot {
	case "menu":
		u.topbar.open.shotOpen = true
	case "add":
		u.startServerAdd()
		u.servers.add.host.SetText("dev")
	case "connecting", "failed", "trust", "password", "outdated":
		o.start("devbox")
		o.installed, o.at = true, api.ServerInstalling
	case "folders", "relocate":
		o.start("devbox")
		o.path.SetText("~/src/")
	case "stop":
		u.servers.settings.stop.begin("gpu-box")
	case "tab", "reconnecting":
		u.showServerProject("devbox")
	case "footer":
		u.model.quota.pin(backend.Key("devbox", ""), []backend.QuotaPlan{shotUsagePlan(claudeKind)})
		go u.whenServerRead(func() { u.showServerProject("devbox") })
	case "bell":
		go u.whenServerRead(u.shotBellItems)
	case "noagent":
		go u.showAgentless("devbox")
	}
	if shot == "relocate" {
		tabs, _ := u.model.projectTabs()
		for _, t := range tabs {
			if t.server == "devbox" {
				o.relocating = relocateAsk{server: "devbox", project: t.ID, name: t.Name, path: t.Path}
			}
		}
	}
	if shot == "reconnecting" {
		u.model.setServerReconnecting("devbox", true)
	}
	if _, held := u.model.serverRuntime(*flagSettingsScope); held && *flagSettings != "" {
		tabs, _ := u.model.projectTabs()
		u.settings.show(serverScope(*flagSettingsScope), settingsProjectsOf(tabs))
		u.settings.providers.open = *flagSettingsProvider
	}
	return nil
}

func (u *window) showServerProject(server string) {
	tabs, _ := u.model.projectTabs()
	for _, t := range tabs {
		if t.server == server {
			u.showProject(t.ID)
			return
		}
	}
}

// showAgentless shows server's first project once its providers were read,
// each of them read as missing there.
func (u *window) showAgentless(server string) {
	book := u.model.providersOn(server)
	for i := 0; i < 50 && !book.snapshot().loaded; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	book.mu.Lock()
	for i := range book.machine.list {
		book.machine.list[i].installed = false
	}
	book.mu.Unlock()
	u.showServerProject(server)
	u.model.invalidate()
}

// whenServerRead runs then once devbox's projects are in the stores: the
// server is read off the frame, after the shot's setup.
func (u *window) whenServerRead(then func()) {
	for range 50 {
		if _, ok := u.firstSessionOf("devbox"); ok {
			then()
			u.model.invalidate()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// firstSessionOf is the first session of server's projects, "" the window's own.
func (u *window) firstSessionOf(server string) (string, bool) {
	u.model.mu.Lock()
	defer u.model.mu.Unlock()
	for _, p := range u.model.projects {
		if backend.ServerOf(p.ID) == server && len(p.Sessions) > 0 {
			return p.Sessions[0].ID, true
		}
	}
	return "", false
}

// shotBellItems puts a devbox session waiting and a local one done in the bell.
func (u *window) shotBellItems() {
	for server, state := range map[string]string{"devbox": statusWaiting, "": statusDone} {
		if id, ok := u.firstSessionOf(server); ok {
			data, err := json.Marshal(api.SessionStatus{ID: id, State: state})
			if err == nil {
				err = u.model.applyStatus(u.ctx, backend.Event{Name: api.SessionStatusEvent.Name, Data: data})
			}
			u.logErr("shot status", err)
		}
	}
}

// openForShot opens the Open project menu under the "+" it is laid at.
func (t *topbar) openForShot(gtx C) {
	if !t.open.shotOpen {
		return
	}
	t.open.shotOpen = false
	t.open.popover.OpenAt(image.Pt(0, gtx.Dp(ui.BarButtonSize)))
}

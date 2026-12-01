package servers

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// memStore is the workspace database's servers table, in memory.
type memStore struct {
	mu      sync.Mutex
	servers []api.ServerConfig
}

func (m *memStore) Servers() ([]api.ServerConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.servers), nil
}

func (m *memStore) SaveServer(c api.ServerConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := slices.IndexFunc(m.servers, func(s api.ServerConfig) bool { return s.ID == c.ID }); i >= 0 {
		c.Seen, c.Reconnect = m.servers[i].Seen, m.servers[i].Reconnect
		m.servers[i] = c
		return nil
	}
	m.servers = append(m.servers, c)
	return nil
}

func (m *memStore) ServerConnected(id string, seen api.ServerSeen) error {
	return m.update(id, func(c *api.ServerConfig) { c.Seen, c.Reconnect = seen, true })
}

func (m *memStore) ServerLeft(id string) error {
	return m.update(id, func(c *api.ServerConfig) { c.Reconnect = false })
}

func (m *memStore) update(id string, change func(*api.ServerConfig)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.servers {
		if m.servers[i].ID == id {
			change(&m.servers[i])
		}
	}
	return nil
}

func (m *memStore) DeleteServer(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.servers = slices.DeleteFunc(m.servers, func(s api.ServerConfig) bool { return s.ID == id })
	return nil
}

func TestDestinationArg(t *testing.T) {
	for _, tc := range []struct {
		in, want, err string
	}{
		{in: "devbox", want: "devbox"},
		{in: "ana@10.0.4.12", want: "ana@10.0.4.12"},
		{in: "ana@10.0.4.12:2222", want: "ssh://ana@10.0.4.12:2222"},
		{in: "staging.internal:22", want: "ssh://staging.internal:22"},
		{in: "ana@[::1]:2222", want: "ssh://ana@[::1]:2222"},
		{in: "", err: "needs an ssh destination"},
		{in: "-oProxyCommand=evil", err: "starts with a dash"},
		{in: "dev box", err: "space or a control character"},
	} {
		got, err := destinationArg(tc.in)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("destinationArg(%q) err = %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("destinationArg(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestSaveDefaultsTheNameAndSendsTheList(t *testing.T) {
	var sent [][]api.Server
	s := New(&memStore{}, "1.0.0", nil, func(name string, data any) {
		if name == api.ServersEvent.Name {
			sent = append(sent, data.([]api.Server))
		}
	})
	got, err := s.Save(context.Background(), api.SaveServerOptions{Destination: " ana@devbox "})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "ana@devbox" || got.Destination != "ana@devbox" || got.ID == "" || got.State != api.ServerDisconnected {
		t.Errorf("Save = %+v, want the trimmed destination as its name, an id, disconnected", got)
	}
	renamed, err := s.Save(context.Background(), api.SaveServerOptions{ID: got.ID, Name: "devbox", Destination: "devbox"})
	if err != nil || renamed.ID != got.ID || renamed.Name != "devbox" {
		t.Errorf("edit = %+v, %v", renamed, err)
	}
	if len(sent) != 2 || len(sent[1]) != 1 || sent[1][0].Name != "devbox" {
		t.Errorf("lists sent = %+v, want one per save, the last with the edit", sent)
	}
	if _, err := s.Save(context.Background(), api.SaveServerOptions{ID: "nope", Destination: "devbox"}); err == nil {
		t.Error("saved over a server that does not exist")
	}
	if _, err := s.Save(context.Background(), api.SaveServerOptions{Destination: "-x"}); err == nil {
		t.Error("saved a destination ssh reads as an option")
	}
}

func TestConnectNamesAMissingServer(t *testing.T) {
	s := New(&memStore{}, "1.0.0", nil, func(string, any) {})
	if _, err := s.Connect(context.Background(), api.ServerIDOptions{ID: "nope"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("err = %v, want one naming the server", err)
	}
}

func TestQuestionsNeedTheKeyOfAConnection(t *testing.T) {
	s := New(&memStore{}, "1.0.0", nil, func(string, any) {})
	if _, err := s.Ask(context.Background(), api.ServerAskOptions{Prompt: "Password: "}); err == nil {
		t.Error("a question with no key was asked")
	}
	if _, err := s.Answer(context.Background(), api.AnswerServerOptions{ID: "q"}); err == nil {
		t.Error("answered a question nobody asked")
	}
}

func TestParseProbe(t *testing.T) {
	out := "os Linux\narch x86_64\nown lich 0.9.0\nown server 0.9.0\npath /usr/bin/lich\nonpath lich 1.0.0\nonpath server 0.9.0\n"
	want := probe{os: "Linux", arch: "x86_64", own: "0.9.0", path: "/usr/bin/lich", onPath: "1.0.0", server: "0.9.0"}
	if got := parseProbe(out); got != want {
		t.Errorf("parseProbe = %+v, want %+v", got, want)
	}
	if got := parseProbe("os Linux\narch aarch64\n"); got != (probe{os: "Linux", arch: "aarch64"}) {
		t.Errorf("a server with no lich = %+v", got)
	}
}

func TestChecksum(t *testing.T) {
	sums := "aaa  lich-v1.0.0-amd64.deb\nbbb *lich-v1.0.0-linux-amd64.tar.zst\n"
	if got := checksum(sums, "lich-v1.0.0-linux-amd64.tar.zst"); got != "bbb" {
		t.Errorf("checksum = %q, want bbb", got)
	}
	if got := checksum(sums, "lich-v1.0.0-linux-arm64.tar.zst"); got != "" {
		t.Errorf("checksum of a missing asset = %q", got)
	}
}

func TestSSHHosts(t *testing.T) {
	home := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(home, ".ssh", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config", `# work
Include config.d/*
Host devbox dev-staging
    HostName 10.0.4.12
    User ana
    User bob
Host *.internal !secret
    User deploy
Host=gpu-box
	HostName = gpu.lan
Match host foo
    User nobody
Host "quoted"
Include ~/.ssh/missing
`)
	write("config.d/extra", "Host extra\n  User eve\nHost devbox\n  User zed\n")
	s := New(&memStore{}, "1.0.0", nil, func(string, any) {})
	s.home = home
	got, err := s.SSHHosts(context.Background(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	want := []api.SSHHost{
		{Name: "extra", User: "eve"},
		{Name: "devbox", User: "zed", HostName: "10.0.4.12"},
		{Name: "dev-staging", User: "ana", HostName: "10.0.4.12"},
		{Name: "gpu-box", HostName: "gpu.lan"},
		{Name: "quoted"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("SSHHosts = %+v\nwant %+v", got, want)
	}
	s.home = t.TempDir()
	if got, _ := s.SSHHosts(context.Background(), api.None{}); len(got) != 0 {
		t.Errorf("with no ~/.ssh/config = %+v, want none", got)
	}
}

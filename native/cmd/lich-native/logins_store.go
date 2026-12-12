package main

import (
	"context"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// sandboxed is a session row's answer for one that runs confined.
const sandboxed = "on"

// loginsStore is what each project's browser pages keep, as the backend last
// told it (browser.Logins, then api.BrowserLoginsEvent).
type loginsStore struct {
	mu        sync.Mutex
	byProject map[string]api.BrowserLogins
}

func (s *loginsStore) set(l api.BrowserLogins) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byProject == nil {
		s.byProject = map[string]api.BrowserLogins{}
	}
	s.byProject[l.ID] = l
}

// of is project's logins, false until the backend told them.
func (s *loginsStore) of(project string) (api.BrowserLogins, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.byProject[project]
	return l, ok
}

// load reads project's logins. A server's are left out: what its lich keeps
// is on its own disk, not this computer's.
func (s *loginsStore) load(ctx context.Context, client *backend.Client, project string) error {
	if backend.ServerOf(project) != "" {
		return nil
	}
	l, err := client.BrowserLogins(ctx, project)
	if err != nil {
		return err
	}
	s.set(l)
	return nil
}

// loginPages are the labels of project's sessions outside the sandbox with a
// page open that keeps its logins, or that keeps none.
func (m *model) loginPages(project string, keeping bool) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var labels []string
	for _, p := range m.projects {
		if p.ID != project {
			continue
		}
		for _, s := range p.Sessions {
			st, open := m.browsers.states[s.ID]
			confined := s.Sandbox == sandboxed || m.sandbox[s.ID].Confined
			if open && st.Open && st.KeepsLogins == keeping && !confined {
				labels = append(labels, s.Label)
			}
		}
	}
	return labels
}

// projectOfSession is the open project session id is in, false for none.
func (m *model) projectOfSession(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, _ := m.sessionAt(id)
	if p == nil {
		return "", false
	}
	return p.ID, true
}

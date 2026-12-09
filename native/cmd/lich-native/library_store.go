package main

import (
	"context"
	"log"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// libraryStore is lich's library as the backend last read it, one per window:
// the user's scope loaded at start, a project's once a screen shows its scope,
// and every one of them again on each api.LibraryChangedEvent; read by the
// Skills, MCP servers and Plugins screens and their nav counts.
type libraryStore struct {
	mu     sync.Mutex
	lib    backend.Library
	loaded bool
	// projects are the scopes of the projects asked about, by path; a path
	// asked about and not loaded yet is in asked.
	projects map[string]backend.Library
	asked    map[string]bool
	// servers is each server's user scope, by id.
	servers map[string]backend.Library
	// reads counts the loads, so a screen that reads the library some other
	// way (the Bot tab's MCP servers) knows when to read again.
	reads int
}

// generation is how many times the library was loaded.
func (s *libraryStore) generation() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

// load reads the user's scope and every project's already asked about.
func (s *libraryStore) load(ctx context.Context, client *backend.Client) error {
	lib, err := client.Library(ctx, "")
	if err != nil {
		return err
	}
	if server := client.Server(); server != "" {
		s.loadServer(server, lib)
		return nil
	}
	s.mu.Lock()
	s.lib, s.loaded = lib, true
	s.reads++
	paths := make([]string, 0, len(s.asked))
	for p := range s.asked {
		paths = append(paths, p)
	}
	s.mu.Unlock()
	for _, p := range paths {
		if err := s.loadProject(ctx, client, p); err != nil {
			return err
		}
	}
	return nil
}

func (s *libraryStore) loadServer(server string, lib backend.Library) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	if s.servers == nil {
		s.servers = map[string]backend.Library{}
	}
	s.servers[server] = lib
}

// ofServer is server's user scope, false before the first read.
func (s *libraryStore) ofServer(server string) (backend.Library, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib, ok := s.servers[server]
	return lib, ok
}

// forget drops what server said: its user scope and its projects'.
func (s *libraryStore) forget(server string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.servers, server)
	forgetServer(s.projects, server)
	forgetServer(s.asked, server)
}

func (s *libraryStore) loadProject(ctx context.Context, client *backend.Client, project string) error {
	lib, err := client.For(project).Library(ctx, project)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.projects == nil {
		s.projects = map[string]backend.Library{}
	}
	s.projects[project] = lib
	s.mu.Unlock()
	return nil
}

// snapshot is the library in project's scope ("" for the user's on client's
// lich), false
// until it was read; a project not asked about yet is read in the background,
// then done runs.
func (s *libraryStore) snapshot(ctx context.Context, client *backend.Client, project string, done func()) (backend.Library, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if project == "" && client != nil && client.Server() != "" {
		lib, ok := s.servers[client.Server()]
		return lib, ok
	}
	if project == "" {
		return s.lib, s.loaded
	}
	if lib, ok := s.projects[project]; ok {
		return lib, true
	}
	if !s.asked[project] && client != nil {
		if s.asked == nil {
			s.asked = map[string]bool{}
		}
		s.asked[project] = true
		go func() {
			if err := s.loadProject(ctx, client, project); err != nil {
				log.Printf("library: read %s: %v", project, err)
			}
			done()
		}()
	}
	return backend.Library{}, false
}

// newCount is how many found items of kind appeared on server's lich ("" for
// this computer's) since the last visit.
func (s *libraryStore) newCount(server, kind string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib := s.lib
	if server != "" {
		lib = s.servers[server]
	}
	n := 0
	for _, f := range lib.Found {
		if f.Kind == kind && f.New {
			n++
		}
	}
	return n
}

// setSwitch files a switch the person just pressed on server's lich, until
// the backend's answer replaces it.
func (s *libraryStore) setSwitch(server string, opts api.LibrarySwitchOptions) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lib := s.lib
	if server != "" {
		lib = s.servers[server]
	}
	if opts.Project != "" {
		lib = s.projects[opts.Project]
	}
	items := lib.Skills
	switch opts.Kind {
	case api.LibraryMCP:
		items = lib.MCP
	case api.LibraryPluginKind:
		items = lib.Plugins
	}
	for i, it := range items {
		if it.Name != opts.Name {
			continue
		}
		for j, sw := range it.Switches {
			if sw.Provider == opts.Provider && sw.Profile == opts.Profile {
				items[i].Switches[j].On = opts.On
			}
		}
	}
}

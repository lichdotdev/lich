package main

import (
	"context"
	"log"
	"maps"
	"slices"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// worktreesStore is each project's worktrees as the backend last read them. A
// removal or a creation reaches it as api.WorktreesEvent; the sizes and the
// merged pull requests, which are slow, are read only for the projects on screen.
type worktreesStore struct {
	ctx        context.Context
	client     *backend.Client
	forge      func(path string) string
	invalidate func()

	mu    sync.Mutex
	reads map[string]*worktreesRead // by project path
}

type worktreesRead struct {
	projectID string
	list      []api.WorktreeFacts
	err       string
	loaded    bool
	shown     bool
	// owed is a read the list is waiting for; stop ends the one running.
	owed bool
	stop context.CancelFunc
	// sizes is by worktree, merged by commit; measured are the sizes read
	// since the project came on screen.
	sizes    map[string]int64
	merged   map[string]backend.PullRequest
	measured map[string]bool
}

// worktreesSeen is a project's worktrees as a frame draws them.
type worktreesSeen struct {
	list   []api.WorktreeFacts
	err    string
	loaded bool
	sizes  map[string]int64
	merged map[string]backend.PullRequest
}

func newWorktreesStore(ctx context.Context, c *backend.Client, forge func(path string) string, invalidate func()) *worktreesStore {
	return &worktreesStore{ctx: ctx, client: c, forge: forge, invalidate: invalidate, reads: map[string]*worktreesRead{}}
}

// follow is called each frame with the projects whose worktrees are on screen:
// it starts the reads owed and ends the ones of a project that left.
func (s *worktreesStore) follow(projects []settingsProject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for path, r := range s.reads {
		if r.shown && !slices.ContainsFunc(projects, func(p settingsProject) bool { return p.path == path }) {
			r.shown = false
			r.end()
		}
	}
	for _, p := range projects {
		r := s.reads[p.path]
		if r == nil {
			r = &worktreesRead{sizes: map[string]int64{}, merged: map[string]backend.PullRequest{}}
			s.reads[p.path] = r
		}
		if !r.shown {
			r.shown, r.owed, r.projectID, r.measured = true, true, p.id, map[string]bool{}
		}
		if r.owed {
			s.start(p.path, r)
		}
	}
}

func (r *worktreesRead) end() {
	if r.stop != nil {
		r.stop()
	}
}

// start reads path's worktrees in place of the read running.
func (s *worktreesStore) start(path string, r *worktreesRead) {
	r.end()
	ctx, stop := context.WithCancel(s.ctx)
	r.owed, r.stop = false, stop
	go func() {
		defer stop()
		s.load(ctx, path, r)
	}()
}

// changed is api.WorktreesEvent: path's list is read again when it is on
// screen, and at its next visit otherwise.
func (s *worktreesStore) changed(path string) {
	s.mu.Lock()
	if r := s.reads[path]; r != nil {
		r.owed = true
	}
	s.mu.Unlock()
}

func (s *worktreesStore) of(path string) worktreesSeen {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.reads[path]
	if r == nil {
		return worktreesSeen{}
	}
	return worktreesSeen{list: r.list, err: r.err, loaded: r.loaded, sizes: maps.Clone(r.sizes), merged: maps.Clone(r.merged)}
}

// fresh reads the project's worktrees now, for a removal that must not act on
// what was drawn.
func (s *worktreesStore) fresh(projectID, path string) ([]api.WorktreeFacts, error) {
	return s.client.For(path).Worktrees(s.ctx, projectID, path)
}

// load reads the list, then what is slow about it. A read that was ended
// writes nothing: the one that took its place does.
func (s *worktreesStore) load(ctx context.Context, path string, r *worktreesRead) {
	client := s.client.For(path)
	list, err := client.Worktrees(ctx, r.projectID, path)
	if !s.put(ctx, func() {
		r.loaded, r.err = true, ""
		if err != nil {
			r.err = backend.ErrorText(err)
			return
		}
		r.list = list
	}) || err != nil {
		return
	}
	s.loadMerged(ctx, client, path, r, list)
	for _, wt := range list {
		s.mu.Lock()
		done := r.measured[wt.Path]
		s.mu.Unlock()
		if done {
			continue
		}
		size, err := client.WorktreeSize(ctx, wt.Path)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("worktree size: %v", err)
			continue
		}
		if !s.put(ctx, func() { r.sizes[wt.Path], r.measured[wt.Path] = size, true }) {
			return
		}
	}
}

// loadMerged asks for the merged pull requests of the commits outside the
// base. A merge does not come undone, so one found is not asked for again; a
// failed lookup leaves the rows saying what git says.
func (s *worktreesStore) loadMerged(ctx context.Context, client *backend.Client, path string, r *worktreesRead, list []api.WorktreeFacts) {
	var commits []string
	s.mu.Lock()
	for _, wt := range list {
		if _, known := r.merged[wt.Head]; wt.Ahead > 0 && !known && !slices.Contains(commits, wt.Head) {
			commits = append(commits, wt.Head)
		}
	}
	s.mu.Unlock()
	if len(commits) == 0 {
		return
	}
	found, err := client.MergedPullRequests(ctx, path, commits)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("worktrees: merged pull requests: %v", err)
		}
		return
	}
	s.put(ctx, func() { maps.Copy(r.merged, found) })
}

// put applies write unless ctx ended, and answers whether it did.
func (s *worktreesStore) put(ctx context.Context, write func()) bool {
	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		return false
	}
	write()
	s.mu.Unlock()
	s.invalidate()
	return true
}

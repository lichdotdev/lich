package main

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

const (
	// refStale is how long the window trusts what it read of an issue or a
	// pull request before it reads it again: a PR merged elsewhere turns
	// purple in the chat within this.
	refStale = 5 * time.Minute
	// refReads is how many numbers the window reads at once: an answer that
	// names thirty runs no thirty forge CLIs together.
	refReads = 4
)

// refStore is what the window knows of the issues and pull requests the
// chat's #numbers name, by checkout. The first number a checkout asks for
// reads its latest hundred in one call; a number not among them is read on
// its own. Every chat pane and the composer's # list read it.
type refStore struct {
	client     *backend.Client
	invalidate func()
	slots      chan struct{}
	now        func() time.Time
	// read and list are the backend calls, a seam for tests.
	read func(ctx context.Context, path string, number int) (api.Ref, error)
	list func(ctx context.Context, path string) ([]api.Ref, error)

	mu    sync.Mutex
	repos map[string]*refRepo
}

type refRepo struct {
	// version moves whenever a number's answer changes, for markdown.Refs.
	version  int
	latest   []api.Ref
	listedAt time.Time
	listing  bool
	nums     map[int]*refEntry
}

type refEntry struct {
	ref    api.Ref
	found  bool
	at     time.Time
	asking bool
}

// refVersion is a checkout's version as markdown compares it.
type refVersion struct {
	path    string
	version int
}

func newRefStore(c *backend.Client, invalidate func()) *refStore {
	s := &refStore{client: c, invalidate: invalidate, slots: make(chan struct{}, refReads), now: time.Now, repos: map[string]*refRepo{}}
	s.read = func(ctx context.Context, path string, number int) (api.Ref, error) {
		return s.client.For(path).Reference(ctx, path, number)
	}
	s.list = func(ctx context.Context, path string) ([]api.Ref, error) {
		return s.client.For(path).References(ctx, path)
	}
	return s
}

func (s *refStore) repo(path string) *refRepo {
	r := s.repos[path]
	if r == nil {
		r = &refRepo{nums: map[int]*refEntry{}}
		s.repos[path] = r
	}
	return r
}

// look is #number of path's repository as last read, and whether it is an
// issue or a pull request there. It starts a read when there is none or the
// last is stale.
func (s *refStore) look(path string, number int) (api.Ref, bool) {
	if path == "" || number <= 0 {
		return api.Ref{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repo(path)
	if r.listedAt.IsZero() {
		// the first number waits for the list, which answers most at once
		s.startList(path, r)
	}
	e := r.nums[number]
	if e == nil {
		e = &refEntry{}
		r.nums[number] = e
	}
	if !r.listing && !e.asking && (e.at.IsZero() || s.now().Sub(e.at) >= refStale) {
		e.asking = true
		go s.readOne(path, number)
	}
	return e.ref, e.found
}

// latest is path's issues and pull requests touched last, for the composer's
// # list, read again when stale; loading is true until the first read lands.
func (s *refStore) latest(path string) (refs []api.Ref, loading bool) {
	if path == "" {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repo(path)
	if r.listedAt.IsZero() || s.now().Sub(r.listedAt) >= refStale {
		s.startList(path, r)
	}
	return r.latest, r.listedAt.IsZero()
}

// home is path's repository as "owner/repo", read off the addresses of its
// latest refs, "" for a checkout whose list holds none on GitHub; known is
// false until the first read lands.
func (s *refStore) home(path string) (repo string, known bool) {
	refs, loading := s.latest(path)
	for _, ref := range refs {
		if rest, ok := strings.CutPrefix(ref.URL, "https://github.com/"); ok {
			owner, after, _ := strings.Cut(rest, "/")
			name, _, _ := strings.Cut(after, "/")
			return owner + "/" + name, true
		}
	}
	return "", !loading
}

func (s *refStore) version(path string) refVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return refVersion{path: path, version: s.repo(path).version}
}

// startList reads path's latest refs unless a read is on its way. Held: s.mu.
func (s *refStore) startList(path string, r *refRepo) {
	if r.listing {
		return
	}
	r.listing = true
	go s.readList(path)
}

func (s *refStore) readList(path string) {
	s.slots <- struct{}{}
	refs, err := s.list(context.Background(), path)
	<-s.slots
	s.mu.Lock()
	r := s.repo(path)
	if r.listedAt.IsZero() {
		// an empty list still answers whose repository this is
		r.version++
	}
	r.listing, r.listedAt = false, s.now()
	if err != nil {
		log.Printf("issues and pull requests of %s: %v", path, err)
	} else {
		r.latest = refs
		for _, ref := range refs {
			s.settle(r, ref.Number, ref, true)
		}
	}
	s.mu.Unlock()
	s.invalidate()
}

func (s *refStore) readOne(path string, number int) {
	s.slots <- struct{}{}
	ref, err := s.read(context.Background(), path, number)
	<-s.slots
	if err != nil {
		log.Printf("#%d of %s: %v", number, path, err)
	}
	s.mu.Lock()
	// an answer for no number, or another, names nothing this one could be
	s.settle(s.repo(path), number, ref, err == nil && ref.Number == number)
	s.mu.Unlock()
	s.invalidate()
}

// settle stores number's answer and moves the version when it changed what
// the chat draws. Held: s.mu.
func (s *refStore) settle(r *refRepo, number int, ref api.Ref, found bool) {
	e := r.nums[number]
	if e == nil {
		e = &refEntry{}
		r.nums[number] = e
	}
	if e.found != found || e.ref != ref {
		r.version++
	}
	e.ref, e.found, e.at, e.asking = ref, found, s.now(), false
}

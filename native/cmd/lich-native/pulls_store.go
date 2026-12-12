package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// pendingRecheck is how often a pull request still settling is read again
// while it is on screen.
const pendingRecheck = 10 * time.Second

// pullsRead is one backend read: its last answer, and whether a newer one is
// owed or on its way.
type pullsRead[T any] struct {
	val     T
	err     string
	loaded  bool
	loading bool
	stale   bool
	at      time.Time
}

// pullsStore is the window's pull request reads for the Pulls screen. A write
// through lich comes back as PRChangedEvent and marks everything stale; the
// screen reads what it draws each frame, which fetches what is missing or
// stale, one read per key at a time.
type pullsStore struct {
	ctx        context.Context
	client     *backend.Client
	forges     *forgeStore
	invalidate func()

	mu sync.Mutex
	// staledAt is when every read was last owed a newer answer.
	staledAt  time.Time
	lists     map[string]*pullsRead[[]backend.PRSummary]
	details   map[string]*pullsRead[*backend.PRDetail]
	rules     map[string]*pullsRead[*backend.BranchRules]
	conflicts map[string]*pullsRead[[]string]
	checkouts map[string]*pullsRead[[]backend.Worktree]
	diffs     map[string]*pullsRead[string]
	// ranges is by checkout and commits, and never stale: commits do not
	// change.
	ranges   map[string]*pullsRead[backend.CommitRangeDiff]
	talks    map[string]*pullsRead[*backend.PRConversation]
	accounts map[string]*pullsRead[backend.GitHubAccountState]
	// avatars is by address, and never stale: GitHub's address changes with
	// the picture.
	avatars map[string]*pullsRead[*ui.AvatarImage]
	logs    map[string]*pullsRead[backend.JobLog] // by the job's address
}

func newPullsStore(ctx context.Context, c *backend.Client, forges *forgeStore, invalidate func()) *pullsStore {
	return &pullsStore{
		ctx: ctx, client: c, forges: forges, invalidate: invalidate,
		lists:     map[string]*pullsRead[[]backend.PRSummary]{},
		details:   map[string]*pullsRead[*backend.PRDetail]{},
		rules:     map[string]*pullsRead[*backend.BranchRules]{},
		conflicts: map[string]*pullsRead[[]string]{},
		checkouts: map[string]*pullsRead[[]backend.Worktree]{},
		diffs:     map[string]*pullsRead[string]{},
		ranges:    map[string]*pullsRead[backend.CommitRangeDiff]{},
		talks:     map[string]*pullsRead[*backend.PRConversation]{},
		accounts:  map[string]*pullsRead[backend.GitHubAccountState]{},
		avatars:   map[string]*pullsRead[*ui.AvatarImage]{},
		logs:      map[string]*pullsRead[backend.JobLog]{},
	}
}

// read answers key's last value and starts load when there is none yet, or a
// newer one is owed and nothing is fetching it.
func read[T any](s *pullsStore, entries map[string]*pullsRead[T], key string, load func() (T, error)) pullsRead[T] {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := entries[key]
	if !ok {
		e = &pullsRead[T]{}
		entries[key] = e
	}
	if (!e.loaded || e.stale) && !e.loading {
		e.loading, e.stale = true, false
		go func() {
			val, err := load()
			s.mu.Lock()
			e.loading, e.loaded, e.at = false, true, time.Now()
			e.val, e.err = val, ""
			if err != nil {
				e.err = backend.ErrorText(err)
			}
			s.mu.Unlock()
			s.invalidate()
		}()
	}
	return *e
}

func (s *pullsStore) lastStale() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.staledAt
}

func staleAll[T any](entries map[string]*pullsRead[T]) {
	for _, e := range entries {
		e.stale = true
	}
}

// stale owes every read a newer answer: a write landed, the user asked, the
// screen or the window came back into view, or prRecheck passed.
func (s *pullsStore) stale() {
	s.mu.Lock()
	s.staledAt = time.Now()
	staleAll(s.lists)
	staleAll(s.details)
	staleAll(s.rules)
	staleAll(s.conflicts)
	staleAll(s.checkouts)
	staleAll(s.diffs)
	staleAll(s.talks)
	staleAll(s.accounts)
	// A finished job's log never changes: only one that failed is read again.
	for _, log := range s.logs {
		log.stale = log.stale || log.err != ""
	}
	s.mu.Unlock()
	s.invalidate()
}

func (s *pullsStore) list(path string, state pullsState) pullsRead[[]backend.PRSummary] {
	return read(s, s.lists, path+"\x00"+string(state), func() ([]backend.PRSummary, error) {
		return s.client.For(path).ListPullRequests(s.ctx, path, string(state))
	})
}

// detail reads pull request number, again every pendingRecheck while it is
// still settling (stillSettling).
func (s *pullsStore) detail(path string, number int) pullsRead[*backend.PRDetail] {
	key := fmt.Sprint(path, "\x00", number)
	s.mu.Lock()
	if e, ok := s.details[key]; ok && e.val != nil && stillSettling(*e.val) && time.Since(e.at) >= pendingRecheck {
		e.stale = true
	}
	s.mu.Unlock()
	return read(s, s.details, key, func() (*backend.PRDetail, error) {
		return s.client.For(path).PullRequestDetail(s.ctx, path, number)
	})
}

// stillSettling is a pull request whose answer GitHub has not finished: a check
// still running, or mergeability it reads UNKNOWN while it recomputes after a
// push to the branch or its base. Nothing announces the end of either.
func stillSettling(d backend.PRDetail) bool {
	if d.Checks.Pending > 0 {
		return true
	}
	return d.State == "OPEN" && (d.Mergeable == "UNKNOWN" || d.MergeStateStatus == "UNKNOWN")
}

// The reads below are GitHub's alone: on a GitLab checkout they answer
// nothing without asking, so no screen reaches an RPC GitLab refuses.

func (s *pullsStore) branchRules(path, base string) *backend.BranchRules {
	if s.forges.gitLab(path) {
		return nil
	}
	return read(s, s.rules, path+"\x00"+base, func() (*backend.BranchRules, error) {
		return s.client.For(path).BranchRules(s.ctx, path, base)
	}).val
}

func (s *pullsStore) conflictFiles(path string, d *backend.PRDetail) pullsRead[[]string] {
	if s.forges.gitLab(path) {
		return pullsRead[[]string]{}
	}
	return read(s, s.conflicts, d.URL, func() ([]string, error) {
		return s.client.For(path).PullRequestConflicts(s.ctx, path, d.Number, d.BaseRefName, d.URL)
	})
}

func (s *pullsStore) diff(path string, number int) pullsRead[string] {
	return read(s, s.diffs, fmt.Sprint(path, "\x00", number), func() (string, error) {
		return s.client.For(path).PullRequestDiff(s.ctx, path, number)
	})
}

func (s *pullsStore) commitRange(path, first, last string) pullsRead[backend.CommitRangeDiff] {
	return read(s, s.ranges, path+"\x00"+first+".."+last, func() (backend.CommitRangeDiff, error) {
		return s.client.For(path).CommitRangeDiff(s.ctx, path, first, last)
	})
}

func (s *pullsStore) jobLog(path, url string) pullsRead[backend.JobLog] {
	return read(s, s.logs, url, func() (backend.JobLog, error) {
		return s.client.For(path).JobLog(s.ctx, path, url)
	})
}

func (s *pullsStore) conversation(path string, number int) pullsRead[*backend.PRConversation] {
	if s.forges.gitLab(path) {
		return pullsRead[*backend.PRConversation]{loaded: true}
	}
	return read(s, s.talks, fmt.Sprint(path, "\x00", number), func() (*backend.PRConversation, error) {
		return s.client.For(path).PullRequestConversation(s.ctx, path, number)
	})
}

// avatar is the picture at url, an author's Avatar; nil while it loads, when
// it failed, or when there is none.
func (s *pullsStore) avatar(path, url string) *ui.AvatarImage {
	if url == "" || s.forges.gitLab(path) {
		return nil
	}
	return read(s, s.avatars, url, func() (*ui.AvatarImage, error) {
		data, err := s.client.For(path).PullRequestAvatar(s.ctx, path, url)
		if err != nil {
			return nil, err
		}
		return decodeAuthorAvatar(data)
	}).val
}

func (s *pullsStore) account(path string) pullsRead[backend.GitHubAccountState] {
	if s.forges.gitLab(path) {
		return pullsRead[backend.GitHubAccountState]{loaded: true}
	}
	return read(s, s.accounts, path, func() (backend.GitHubAccountState, error) {
		return s.client.For(path).GitHubAccountOf(s.ctx, path)
	})
}

func (s *pullsStore) checkoutsOf(path string) []backend.Worktree {
	return read(s, s.checkouts, path, func() ([]backend.Worktree, error) {
		return s.client.For(path).ListCheckouts(s.ctx, path)
	}).val
}

// checkoutsChanged owes path's checkouts a newer answer.
func (s *pullsStore) checkoutsChanged(path string) {
	s.mu.Lock()
	if e := s.checkouts[path]; e != nil {
		e.stale = true
	}
	s.mu.Unlock()
}

// freshCheckouts reads path's checkouts now, for an action that must not act
// on a directory removed since the screen was drawn.
func (s *pullsStore) freshCheckouts(path string) ([]backend.Worktree, error) {
	list, err := s.client.For(path).ListCheckouts(s.ctx, path)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.checkouts[path] = &pullsRead[[]backend.Worktree]{val: list, loaded: true, at: time.Now()}
	s.mu.Unlock()
	return list, nil
}

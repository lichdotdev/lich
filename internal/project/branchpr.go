package project

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// The pull request of each checkout's branch has one reader, here. The cards'
// badges hear every read as api.BranchPullRequestEvent, and a merge made
// outside lich (on github.com, with gh in a terminal, by an agent) is told to
// the agents in its checkout from the same reads, the way the Pulls screen's
// merge is.

// branchPRTick is how often the watch reads the pull request of every checkout
// it follows: one gh call per checkout, for a badge and a merge notice that
// read as fine a minute late.
const branchPRTick = time.Minute

// prMerged is the state gh reports a merged pull request in.
const prMerged = "MERGED"

// prReviewPending is a review its author has not submitted yet.
const prReviewPending = "PENDING"

// branchPRs is what the watch last read at each checkout, and which reads are
// running. A path in last was read at least once; its value is nil for a
// branch with no pull request.
type branchPRs struct {
	mu      sync.Mutex
	last    map[string]*PullRequest
	reading map[string]bool
	again   map[string]bool
}

// SetAgentCheckouts wires the checkouts an agent runs in, which the watch reads
// every tick: a pull request opens there whether or not a window is looking.
func (s *Service) SetAgentCheckouts(checkouts func() []string) { s.agentCheckouts = checkouts }

// SetAnnounceMerge wires who tells a checkout's agents that its pull request
// merged (internal/relay AnnounceMerge).
func (s *Service) SetAnnounceMerge(announce func(context.Context, api.AnnounceMergeOptions) (api.None, error)) {
	s.announceMerge = announce
}

// SetPullRequestWatch wires who wants more than the badge from a checkout's
// pull request (internal/relay, watch.go): watched says a checkout holds a
// watch, and read receives what those checkouts' reads found.
func (s *Service) SetPullRequestWatch(watched func(path string) bool, read func(api.PRRead)) {
	s.prWatched, s.prRead = watched, read
}

// RecheckPullRequest reads the pull request of opts.Path's branch again, behind
// the call: the answer arrives as api.BranchPullRequestEvent. A window asks
// when it has seen the branch or the head move, a turn end, or anything else
// gh would answer differently after.
func (s *Service) RecheckPullRequest(_ context.Context, opts api.PathOptions) (api.None, error) {
	go s.readBranchPR(opts.Path)
	return api.None{}, nil
}

// RunBranchPRWatch reads the followed checkouts every branchPRTick, for as long
// as lich runs.
func (s *Service) RunBranchPRWatch() {
	ticker := time.NewTicker(branchPRTick)
	defer ticker.Stop()
	for range ticker.C {
		for _, path := range s.followedCheckouts() {
			s.readBranchPR(path)
		}
		s.refreshLinkedPRs()
		s.followDeliveries()
	}
}

// followedCheckouts is every checkout an agent runs in, and every one whose
// last read found an open pull request, which may merge or close with nobody
// in the checkout. A checkout with neither is read only when a window asks.
func (s *Service) followedCheckouts() []string {
	var paths []string
	if s.agentCheckouts != nil {
		paths = s.agentCheckouts()
	}
	s.prs.mu.Lock()
	defer s.prs.mu.Unlock()
	for path, pr := range s.prs.last {
		if pr != nil && pr.State == prOpen && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	return paths
}

// readBranchPR reads path's pull request, one read at a time per path. One
// asked for while another runs is read again once it ends, since the branch
// may have moved under the first.
func (s *Service) readBranchPR(path string) {
	if !s.prs.claim(path) {
		return
	}
	for {
		s.recordBranchPR(path)
		if !s.prs.release(path) {
			return
		}
	}
}

// recordBranchPR reads path's pull request, reports it and announces a merge
// the read before did not see. A failed read reports nothing and keeps what the
// last one saw, except for a checkout that is gone, which is forgotten.
func (s *Service) recordBranchPR(path string) {
	pr, err := s.BranchPullRequest(path)
	if err != nil {
		if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
			s.prs.forget(path)
			return
		}
		slog.Debug("project: read the pull request of a checkout", "path", path, "err", err)
		return
	}
	merged := s.prs.record(path, pr)
	if s.emit != nil {
		events.Send(s.emit, api.BranchPullRequestEvent, api.BranchPullRequest{Path: path, PR: pr})
	}
	s.reportPullRequestWatch(path, pr)
	s.branchDeliveryRead(path, pr)
	if !merged || s.announceMerge == nil {
		return
	}
	opts := api.AnnounceMergeOptions{Checkout: path, Number: pr.Number, Title: pr.Title, Branch: pr.HeadRefName,
		Base: pr.BaseRefName, Forge: s.forgeOf(path).kind()}
	if _, err := s.announceMerge(context.Background(), opts); err != nil {
		slog.Warn("project: announce a merge made outside lich", "path", path, "err", err)
	}
}

// prWatchFields is what a watch needs beyond the badge's read. A separate gh
// call, so only a checkout that holds a watch pays for it.
const prWatchFields = "headRefOid,statusCheckRollup,reviews"

// reportPullRequestWatch hands a watched checkout's read to the watch. A failed
// read reports nothing: not being able to look is not the same as nothing new.
func (s *Service) reportPullRequestWatch(path string, pr *PullRequest) {
	if pr == nil || s.prWatched == nil || !s.prWatched(path) {
		return
	}
	read := api.PRRead{Path: path, Number: pr.Number, Open: pr.State == prOpen, Forge: s.forgeOf(path).kind()}
	if read.Open {
		if err := s.forgeOf(path).watchRead(path, &read); err != nil {
			slog.Debug("project: read the checks of a watched pull request", "path", path, "err", err)
			return
		}
	}
	s.prRead(read)
}

func (g githubForge) watchRead(path string, read *api.PRRead) error {
	out, err := g.s.gh(prLookupTimeout, path, "pr", "view", "--json", prWatchFields)
	if err != nil {
		return err
	}
	if err := fillPRRead(read, out); err != nil {
		slog.Warn("project: read the checks of a watched pull request", "path", path, "err", err)
		return err
	}
	return nil
}

func fillPRRead(read *api.PRRead, out []byte) error {
	var v struct {
		HeadRefOid        string      `json:"headRefOid"`
		StatusCheckRollup []checkItem `json:"statusCheckRollup"`
		Reviews           []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"reviews"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return errUnreadableAnswer(err)
	}
	read.Head, read.Checks = v.HeadRefOid, reduceChecks(v.StatusCheckRollup)
	for _, r := range slices.Backward(v.Reviews) {
		if r.State != prReviewPending {
			read.Review = r.ID
			break
		}
	}
	return nil
}

// OpenPullRequest is the open pull request of opts.Path's branch, nil when it
// has none open: the watch's last read when there is
// one, else one gh read, which is not recorded, since only the window's ask
// starts following a checkout. A repository with no remote has none, with no
// gh read.
func (s *Service) OpenPullRequest(_ context.Context, opts api.PathOptions) (*api.PullRequest, error) {
	pr, read := s.prs.lastRead(opts.Path)
	if remotes, ok := gitQuiet(opts.Path, "remote"); !read && ok && strings.TrimSpace(remotes) == "" {
		return nil, nil
	}
	if !read {
		var err error
		if pr, err = s.BranchPullRequest(opts.Path); err != nil {
			return nil, err
		}
	}
	if pr == nil || pr.State != prOpen {
		return nil, nil
	}
	return pr, nil
}

// BranchPullRequest returns the pull request of the branch checked out at path
// whatever its state, nil when the branch has none.
func (s *Service) BranchPullRequest(path string) (*PullRequest, error) {
	pr, err := s.forgeOf(path).branchPullRequest(path)
	if errors.Is(err, errNoPullRequest) {
		return nil, nil
	}
	return pr, err
}

func (g githubForge) branchPullRequest(path string) (*PullRequest, error) {
	return g.s.ghPRView(prLookupTimeout, path, "pr", "view")
}

// ghPRView runs the gh pr view that target names and reads its pull request as
// a badge needs it, nil for none.
func (s *Service) ghPRView(timeout time.Duration, path string, target ...string) (*PullRequest, error) {
	read := func(fields string) ([]byte, error) {
		return s.gh(timeout, path, append(slices.Clone(target), "--json", fields)...)
	}
	out, err := read(prBadgeFields + prChecksField)
	// A fine-grained token cannot read check runs, and gh then answers nothing
	// at all: the badge is read again without them.
	if errors.Is(err, errTokenScope) {
		out, err = read(prBadgeFields)
	}
	if err != nil {
		return nil, err
	}
	var v struct {
		PullRequest
		StatusCheckRollup []checkItem `json:"statusCheckRollup"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	// gh emits `{}` in some no-PR states.
	if v.Number == 0 {
		return nil, nil
	}
	v.Checks = reduceChecks(v.StatusCheckRollup)
	return &v.PullRequest, nil
}

// claim marks a read of path running and answers whether the caller is the one
// to run it; otherwise the running one reads again when it ends.
func (b *branchPRs) claim(path string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.reading == nil {
		b.reading, b.again = map[string]bool{}, map[string]bool{}
	}
	if b.reading[path] {
		b.again[path] = true
		return false
	}
	b.reading[path] = true
	return true
}

// release ends a read of path and answers whether another was asked for
// meanwhile, which the caller then runs.
func (b *branchPRs) release(path string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.again[path] {
		delete(b.again, path)
		return true
	}
	delete(b.reading, path)
	return false
}

// record keeps pr as path's last read and answers whether it is the pull
// request the read before found open, now merged. One first read already
// merged is not announced: it may have merged long before lich started, and
// its agents heard of it then or never will.
func (b *branchPRs) record(path string, pr *PullRequest) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last == nil {
		b.last = map[string]*PullRequest{}
	}
	prev := b.last[path]
	b.last[path] = pr
	return prev != nil && prev.State == prOpen && pr != nil && pr.State == prMerged && pr.Number == prev.Number
}

func (b *branchPRs) lastRead(path string) (*PullRequest, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	pr, read := b.last[path]
	return pr, read
}

func (b *branchPRs) forget(path string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.last, path)
}

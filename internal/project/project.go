// Package project opens project directories through the OS file picker. Project
// metadata (list, active, sessions) lives in internal/store; this service only
// turns a picked directory into a stable identity the window can group its
// terminal sessions under.
package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/sandbox"
)

type Project = api.OpenedProject

// Picker shows native file/directory choosers — zenity in production
// (picker.go), fakes in tests. Returns "" on user cancel.
type Picker interface {
	PickDirectory(title string) (string, error)
	PickFile(title string) (string, error)
	PickSaveFile(title, defaultName string) (string, error)
}

// Service opens project directories via the native file picker.
type Service struct {
	picker Picker
	// runner runs the GitHub CLI for the pull request flows (pr.go); a seam so
	// they are testable without a GitHub remote. Call it through s.gh, which
	// resolves the account the checkout runs as.
	runner ghRunner
	// glab runs the GitLab CLI for a checkout whose remote is a GitLab
	// (forge.go, gitlab.go); nil, as in a test that does not wire it, treats
	// every host but gitlab.com as GitHub. glabProbes caches its host probe.
	glab       glabRunner
	glabProbes glabHosts
	// glabStatus is `glab auth status`'s output, a seam for GitLabAccounts.
	glabStatus func() string
	// forges is the last forge each checkout was answered with (forge.go).
	forges forgeKinds
	// accounts resolves the gh account a checkout's calls run as; nil (the
	// default, and every test that does not wire it) means gh's own active
	// account. Wired to the store in main (ghaccount.go).
	accounts accountLookup
	// projects names the project a directory already belongs to, so Relocate can
	// refuse one the workspace is holding twice. Wired to the store in main;
	// nil answers "nobody owns it", which is what a picked directory is until
	// there is a workspace to ask.
	projects projectLookup
	// bases memoises the base-branch readout and throttles the fetch behind it
	// (basestatus.go). Zero value ready; it holds a mutex, so a Service is
	// passed by pointer and never copied.
	bases baseCache
	// baseRefs remembers the remote base refs just fetched, so a worktree
	// created right after BaseFreshness does not fetch the same ref again.
	baseRefs refetchGuard
	// sessionCheckout is the directory a live session runs in (showcode.go);
	// nil knows none.
	sessionCheckout func(id string) string
	confinedView    func(dir string) (*sandbox.View, bool, error)
	// emit reports a pull request write (prchanged.go); nil reports nothing.
	emit func(name string, data any)
	// closedSessions counts a project's closed sessions by the path they ran in
	// (worktreefacts.go); nil counts none.
	closedSessions func(projectID string) (map[string]int, error)
	// openCheckouts lists the directories open projects and sessions sit in
	// (worktreefacts.go); nil knows none.
	openCheckouts func() ([]string, error)
	// fixes keeps the review threads handed to a session (threadfix.go); nil
	// keeps nothing.
	fixes threadFixStore
	// links keeps the pull requests linked to a session by hand
	// (sessionpr.go); nil keeps nothing.
	links sessionPRStore
	// deliveries keeps the channels' merged pull requests (delivered.go); nil
	// keeps nothing.
	deliveries deliveryStore
	// prs is the pull request watch's last reads (branchpr.go). Zero value
	// ready.
	prs branchPRs
	// agentCheckouts and announceMerge wire the watch to the sessions
	// (branchpr.go); nil follows no checkout and announces nothing.
	agentCheckouts func() []string
	announceMerge  func(context.Context, api.AnnounceMergeOptions) (api.None, error)
	prWatched      func(path string) bool
	prRead         func(api.PRRead)
}

// New returns a project service using the given picker.
func New(picker Picker) *Service {
	return &Service{picker: picker, runner: runGH, glab: runGLab, glabStatus: runGLabStatus}
}

// Open shows the native directory picker and returns the chosen project, or nil
// if the user cancels the dialog.
func (s *Service) Open(_ context.Context, _ api.None) (*Project, error) {
	path, err := s.picker.PickDirectory("Open Project")
	if err != nil {
		return nil, fmt.Errorf("open dialog failed: %w", err)
	}
	if path == "" {
		return nil, nil // cancelled
	}
	return newProject(path), nil
}

// projectLookup names the project already rooted at a directory — its id and
// its name — or two empty strings when no project is.
type projectLookup func(path string) (id, name string)

// SetProjects wires the workspace lookup Relocate validates against. Left
// unset, any picked directory is taken as free.
func (s *Service) SetProjects(lookup projectLookup) {
	s.projects = lookup
}

// Relocate points a stored project at a directory chosen from the picker,
// keeping opts.ID rather than deriving a new one from the path. The id is the
// project's identity in the store — what its sessions hang off and what names
// its worktree directory — so a checkout that was moved or renamed keeps both.
// The name follows the new directory. nil when the user cancels.
//
// A directory another project already sits on is refused: the two rows would
// hold the same path under different ids, and every path-addressed lookup the
// app makes — which project a checkout belongs to, which account its gh calls
// run as — answers with whichever row the query reached first.
func (s *Service) Relocate(ctx context.Context, opts api.ProjectIDOptions) (*Project, error) {
	path, err := s.picker.PickDirectory("Relocate Project")
	if err != nil {
		return nil, fmt.Errorf("open dialog failed: %w", err)
	}
	if path == "" {
		return nil, nil // cancelled
	}
	return s.RelocateTo(ctx, api.RelocateOptions{ID: opts.ID, Path: path})
}

// RelocateTo is Relocate with the directory already chosen, for a backend
// whose window is on another machine and has no picker here.
func (s *Service) RelocateTo(_ context.Context, opts api.RelocateOptions) (*Project, error) {
	path := opts.Path
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("relocate to %q: not an absolute path", path)
	}
	if s.projects != nil {
		if owner, name := s.projects(path); owner != "" && owner != opts.ID {
			return nil, fmt.Errorf("That directory is already the project %q. Open that one instead.", name)
		}
	}
	project := newProject(path)
	project.ID = opts.ID
	return project, nil
}

// Home returns a project rooted at the user's home directory, without a picker.
// The update flow opens an install terminal there when no project is in view, so
// clicking Install never dead-ends on the Home screen.
func (s *Service) Home(_ context.Context, _ api.None) (*Project, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home dir: %w", err)
	}
	return newProject(home), nil
}

// newProject builds a project's stable identity from a chosen directory path.
func newProject(path string) *Project {
	return &Project{ID: projectID(path), Name: filepath.Base(path), Path: path}
}

// Branch returns the current git branch of the project directory, or "" when the
// path is not a git work tree or HEAD is detached (no branch to name). It reads
// the current state on call, so a checkout made after opening is not reflected
// until the branch is resolved again.
func (s *Service) Branch(path string) string {
	out, _ := gitQuiet(path, "symbolic-ref", "--short", "HEAD")
	return strings.TrimSpace(out)
}

type PullRequest = api.PullRequest

// prLookupTimeout caps the gh network call so a slow forge or hung auth prompt
// never stalls the pull request watch (branchpr.go).
const prLookupTimeout = 5 * time.Second

// Exists answers exists over RPC.
func (s *Service) Exists(_ context.Context, opts api.PathOptions) (bool, error) {
	return s.exists(opts.Path), nil
}

// exists reports whether path is still a directory on disk. A stored project
// outlives the folder it points at — the picker guarantees the directory exists
// when a project is first opened, nothing does when one is reopened from a row.
func (s *Service) exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Missing answers missing over RPC.
func (s *Service) Missing(_ context.Context, opts api.PathsOptions) ([]string, error) {
	return s.missing(opts.Paths), nil
}

// missing returns the subset of paths whose directory is no longer there. The
// lists that offer closed projects ask about all their rows at once, so a row
// that cannot be opened as it stands says so before it is clicked.
func (s *Service) missing(paths []string) []string {
	gone := []string{}
	for _, path := range paths {
		if !s.exists(path) {
			gone = append(gone, path)
		}
	}
	return gone
}

// BranchesOf answers branchesOf over RPC.
func (s *Service) BranchesOf(_ context.Context, opts api.PathsOptions) (map[string]string, error) {
	return s.branchesOf(opts.Paths), nil
}

// branchesOf answers Branch for several checkouts at once, keyed by path; a path
// that names no branch — gone, not a repository, a detached HEAD — is left out
// rather than mapped to "", so a caller reads "no branch" from the absence.
//
// The batch exists because the list that asks is a list of parked sessions: it
// wants each row's branch once, when it is drawn, not the per-path poll a live
// card rides (native/cmd/lich-native/model.go, pollGit). Two RPCs per row every
// few seconds is what that poll costs, and a history list is long.
func (s *Service) branchesOf(paths []string) map[string]string {
	branches := map[string]string{}
	for _, path := range paths {
		if branch := s.Branch(path); branch != "" {
			branches[path] = branch
		}
	}
	return branches
}

// PickFile shows the native file picker and returns the chosen file path, or ""
// if the user cancels the dialog.
func (s *Service) PickFile(_ context.Context, opts api.PickFileOptions) (string, error) {
	path, err := s.picker.PickFile(opts.Title)
	if err != nil {
		return "", fmt.Errorf("open dialog failed: %w", err)
	}
	return path, nil
}

// PickDirectory shows the native directory picker and returns the chosen
// directory, or "" if the user cancels the dialog.
func (s *Service) PickDirectory(_ context.Context, opts api.PickFileOptions) (string, error) {
	path, err := s.picker.PickDirectory(opts.Title)
	if err != nil {
		return "", fmt.Errorf("open dialog failed: %w", err)
	}
	return path, nil
}

// PickSaveFile shows the native save dialog seeded with opts.DefaultName and returns
// the chosen destination, or "" if the user cancels.
func (s *Service) PickSaveFile(_ context.Context, opts api.PickSaveFileOptions) (string, error) {
	path, err := s.picker.PickSaveFile(opts.Title, opts.DefaultName)
	if err != nil {
		return "", fmt.Errorf("save dialog failed: %w", err)
	}
	return path, nil
}

type DiffStats = api.DiffStats

// Diff answers diff over RPC.
func (s *Service) Diff(_ context.Context, opts api.PathOptions) (DiffStats, error) {
	return s.diff(opts.Path), nil
}

// diff returns the dirty-file count (modified + untracked), the added/deleted
// line totals against HEAD, the HEAD commit itself and the branch it is on. A
// non-repository path yields the zero value, matching Branch's contract.
//
// One git child on a clean checkout, two on a dirty one: the status read
// answers the branch, the head and everything dirty (status.go), and the line
// totals are asked for only when there is something to total.
func (s *Service) diff(path string) DiffStats {
	status := readWorkTree(path)
	stats := DiffStats{Files: status.files, Head: status.head, Branch: status.branch,
		Merging: mergingFrom(path), Conflicted: status.conflicted, Changes: status.changes,
		Upstream: status.upstream, Ahead: status.ahead, Behind: status.behind}
	// A tree the status read found nothing dirty in has nothing to total, so the
	// second child would spend a process to be told so — on a call the window
	// polls every few seconds per checkout on screen, most of which nobody is
	// editing.
	// The implication runs one way only: untracked files are dirty and produce
	// no numstat lines, so this over-asks rather than under-counts.
	if status.files > 0 {
		if out, ok := gitQuiet(path, "diff", "--numstat", status.base); ok {
			stats.Added, stats.Deleted = numstatTotals(out)
		}
	}
	// Untracked files are invisible to `git diff`; count their lines as
	// additions, the way Warp and forge diff views present a fresh file.
	for _, rel := range status.untracked {
		stats.Added += countFileLines(filepath.Join(path, rel))
	}
	return stats
}

// numstatTotals sums the added and deleted line counts of `git diff --numstat`.
func numstatTotals(out string) (added, deleted int) {
	for line := range strings.Lines(out) {
		cols := strings.Fields(line)
		if len(cols) < 3 {
			continue
		}
		// Binary files report "-" for both counts; Atoi fails and adds zero.
		a, _ := strconv.Atoi(cols[0])
		d, _ := strconv.Atoi(cols[1])
		added += a
		deleted += d
	}
	return added, deleted
}

// countFileLines returns the line count of a text file, or 0 for binaries and
// unreadable files.
func countFileLines(name string) int {
	if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() || info.Size() > maxTextFileBytes {
		return 0
	}
	data, err := os.ReadFile(name)
	if err != nil || len(data) == 0 {
		return 0
	}
	if isBinary(data) {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++ // last line without trailing newline still counts
	}
	return n
}

// projectIDBytes is the number of SHA-256 bytes kept for a project ID (12 hex
// chars) — enough to make collisions a non-issue for a handful of open projects.
const projectIDBytes = 6

// projectID derives a stable, URL- and event-safe ID from the absolute path, so
// the same directory always maps to the same project.
func projectID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:projectIDBytes])
}

// Identify turns a directory path into the same identity the picker would give
// it: the id its sessions and its worktree directory hang off, and the name its
// tab wears. It is the path a caller outside the window hands in — the `lich`
// command line and its MCP tools — so it normalizes what a person or an agent
// types, and validates it here rather than letting a typo become a project.
//
// A leading ~ is expanded because an MCP tool call reaches lich through no shell
// at all: the tilde arrives literally, and a project named "~" is nobody's
// intent. ~user is not expanded — the home directory of another user is not a
// path this ever means.
//
// A relative path is refused rather than resolved. There is no shell at this end
// either: Abs would resolve it against the directory the lich window was
// launched from, which is not the caller's, and the project that opened would be
// a different one than the one asked for with nothing on screen saying so.
func Identify(path string) (*Project, error) {
	path, err := AbsPath(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("no directory at %q", path)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is a file, and a project is a directory", path)
	}
	return newProject(path), nil
}

// AbsPath is the path Identify reads path as, without looking at the disk: what
// a caller comparing it with the projects already open needs, and an answer
// that says nothing about whether the directory exists.
func AbsPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("no path given")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		path = filepath.Join(home, strings.TrimPrefix(path[1:], "/"))
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf(
			"%q is a relative path, and lich would resolve it against its own window's "+
				"directory rather than yours — give the absolute path",
			path,
		)
	}
	return filepath.Clean(path), nil
}

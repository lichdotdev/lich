package relay

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/scope"
)

// Insert is the other half of what an editor needs from lich: put text at a
// session's prompt and leave it there. Send types a task and presses Enter
// behind it, waiting for an answer; an editor's "send this selection" has none
// of that to do. The person reads what landed, adds the question around it, and
// sends it themselves.

const (
	// insertLimit bounds one insertion. Larger than a relayed prompt because it
	// is pasted, not typed a character at a time, and a selection is the
	// ordinary thing to hold a few hundred lines; far under the 1 MiB a terminal
	// frame may carry (internal/terminal.wsReadLimit), which a TUI would choke on
	// long before.
	insertLimit = 64 * 1024
	// defaultInsertWait is how long Insert waits for a session to reach its
	// prompt. An editor action is answered by a person looking at it, so this is
	// short against Send's minutes: a session still starting is worth a few
	// seconds, one stuck past that is the person's to wait out.
	defaultInsertWait = 10 * time.Second
)

type Inserted = api.InsertedText

type InsertOptions = api.InsertTextOptions

// Insert pastes Text at the prompt of the session Target names, without
// sending it. Target resolves the way Send's does. Left empty, Project must
// name where to look — a project by name, or an absolute directory — and the
// session is the one live there: the directory of a session itself wins over
// the root of its project, so an editor open on a worktree reaches the session
// in that worktree and not one beside it. Two candidates are an error naming
// both, never a guess. A confined caller finds only the sessions of its own
// project (rawTargets): the text waits at the prompt, and the next message lich
// delivers there sends it.
//
// The text goes in whole or not at all. A session in the middle of a
// permission prompt is refused: what is typed there is read by the dialog, not
// the prompt. A person's half-written line is not a reason to refuse; the text
// is added to the end of it, which is where it was meant to go.
func (s *Service) Insert(ctx context.Context, opts InsertOptions) (Inserted, error) {
	fromID, target, project, text, waitSeconds := opts.From, opts.Target, opts.Project, opts.Text, opts.WaitSeconds
	wait := defaultInsertWait
	if waitSeconds > 0 {
		wait = min(time.Duration(waitSeconds)*time.Second, MaxWait)
	}
	return s.insert(ctx, fromID, target, project, text, wait)
}

func (s *Service) insert(ctx context.Context, fromID, target, project, text string, wait time.Duration) (Inserted, error) {
	text = sanitize(text)
	if strings.TrimSpace(text) == "" {
		return Inserted{}, errors.New("nothing to insert: the text is empty")
	}
	if len(text) > insertLimit {
		return Inserted{}, fmt.Errorf("text is %d bytes, over the %d limit: "+
			"insert the path of the file instead of its contents", len(text), insertLimit)
	}
	dest, err := s.insertTarget(ctx, fromID, target, project)
	if err != nil {
		return Inserted{}, err
	}
	if err := scope.Target(ctx, dest.Peer.Label, dest.Confined); err != nil {
		return Inserted{}, err
	}
	if s.reportedState(dest.ID) == stateWaiting {
		return Inserted{}, fmt.Errorf(
			"%q is waiting on a permission prompt, and text typed there goes to the dialog "+
				"instead of the prompt: answer it in that session first", dest.Peer.Label)
	}
	if err := s.refuseChat(dest); err != nil {
		return Inserted{}, err
	}
	if err := s.awaitPrompt(dest, wait); err != nil {
		return Inserted{}, err
	}
	if _, err := s.term.Write(context.Background(), api.WriteOptions{ID: dest.ID, Data: paste(text)}); err != nil {
		return Inserted{}, fmt.Errorf("insert into %q: %w", dest.Peer.Label, err)
	}
	return Inserted{
		ID: dest.ID, Label: dest.Peer.Label, Project: dest.Peer.Project, Kind: dest.Peer.Kind, Bytes: len(text),
	}, nil
}

// insertTarget is resolve for a call that may name no session at all.
func (s *Service) insertTarget(ctx context.Context, fromID, target, project string) (candidate, error) {
	named := strings.TrimSpace(target) != ""
	if !named && strings.TrimSpace(project) == "" {
		return candidate{}, errors.New("no session or project given: name the session, " +
			"or the project (or its directory) to find one in")
	}
	found, err := s.roster(fromID)
	if err != nil {
		return candidate{}, err
	}
	found = s.rawTargets(ctx, found)
	if named {
		return pick(ctx, found, target, project)
	}
	matches := narrowToDirectory(ctx, found, project)
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return candidate{}, fmt.Errorf("no live session in %q. %s", project, knownLabels(found))
	default:
		return candidate{}, fmt.Errorf(
			"%d live sessions in %q (%s) — name the one to use",
			len(matches), project, labelsOf(matches),
		)
	}
}

// narrowToDirectory keeps the sessions living in project: those running in the
// directory itself when project is one and any do, otherwise those of the
// project it names or roots.
func narrowToDirectory(ctx context.Context, found []candidate, project string) []candidate {
	var inProject, inDir []candidate
	for _, c := range found {
		if !inProjectNamed(ctx, c.Peer, project) {
			continue
		}
		inProject = append(inProject, c)
		if sameDirectory(ctx, c.Peer.Path, project) {
			inDir = append(inDir, c)
		}
	}
	if len(inDir) > 0 {
		return inDir
	}
	return inProject
}

// inProjectNamed is whether a peer belongs to the project the argument names:
// a directory matches the project rooted there or a session running there,
// anything else matches the project's name. Empty narrows nothing.
func inProjectNamed(ctx context.Context, peer Peer, project string) bool {
	if project == "" {
		return true
	}
	if !looksLikePath(project) {
		return strings.EqualFold(peer.Project, project)
	}
	return sameDirectory(ctx, peer.ProjectPath, project) || sameDirectory(ctx, peer.Path, project)
}

func looksLikePath(name string) bool {
	return strings.ContainsRune(name, '/') ||
		strings.ContainsRune(name, filepath.Separator) ||
		name == "~" || strings.HasPrefix(name, "~/")
}

// sameDirectory is samePath, by the spelling alone for a confined caller: a link
// it made can run through any folder and back, and matching only when the folder
// is there would tell it which exist.
func sameDirectory(ctx context.Context, stored, asked string) bool {
	if scope.Session(ctx) != "" {
		return sameSpelling(stored, asked)
	}
	return samePath(stored, asked)
}

func sameSpelling(a, b string) bool {
	a, b = expandHome(a), expandHome(b)
	return filepath.IsAbs(a) && filepath.IsAbs(b) && filepath.Clean(a) == filepath.Clean(b)
}

// samePath is whether two directories are the same one. The filesystem decides
// where it can — case, symlinks and a trailing separator are not differences
// between two spellings of one directory — and the cleaned strings where one
// of them no longer exists.
func samePath(a, b string) bool {
	if sameSpelling(a, b) {
		return true
	}
	a, b = expandHome(a), expandHome(b)
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, strings.TrimPrefix(path[1:], "/"))
}

func labelsOf(matches []candidate) string {
	labels := make([]string, 0, len(matches))
	for _, c := range matches {
		labels = append(labels, c.Peer.Label)
	}
	return strings.Join(labels, ", ")
}

// refuseChat refuses a session drawn as a chat: it has no terminal prompt
// to paste at, and its message box is the window's, which the backend does
// not type into.
func (s *Service) refuseChat(dest candidate) error {
	ctx, id := context.Background(), api.SessionIDOptions{ID: dest.ID}
	live, err := s.term.Live(ctx, id)
	if err != nil || live {
		return err
	}
	if reachable, err := s.term.Reachable(ctx, id); err != nil || !reachable {
		return err
	}
	return fmt.Errorf("%q is drawn as a chat, whose message box only the window types into: "+
		"send the text as a message instead, or switch the session to its terminal", dest.Peer.Label)
}

// awaitPrompt waits for the session's agent to be sitting at its prompt, up to
// wait. It is awaitFree without the draft check (see Terminal.AtPrompt).
func (s *Service) awaitPrompt(dest candidate, wait time.Duration) error {
	deadline := s.now().Add(wait)
	for !s.term.AtPrompt(dest.ID) {
		live, err := s.term.Live(context.Background(), api.SessionIDOptions{ID: dest.ID})
		if err != nil {
			return err
		}
		if !live {
			return fmt.Errorf("%q stopped before its prompt was ready", dest.Peer.Label)
		}
		if s.now().After(deadline) {
			return fmt.Errorf("%q was not at a prompt after %s: its agent is still starting",
				dest.Peer.Label, wait)
		}
		time.Sleep(readyPoll)
	}
	return nil
}

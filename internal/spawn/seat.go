package spawn

import (
	"context"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// OpenSeat opens the session a member talks in one channel from: Handoff's
// successor (the member's checkout, folder, provider, model, effort and
// profile) that also keeps the member's files key, so the bot's instructions
// and memory are the seat's own artifacts, writable from inside a sandbox.
// label names it at birth: a rename after the start races the provider's own
// naming.
func (s *Service) OpenSeat(ctx context.Context, member, label string) (Session, error) {
	return s.openSession(ctx, request{fromID: member, handoff: true, sharesFiles: true, label: label})
}

// shareFiles writes the caller's files key on session id before its agent
// starts, which is when the sandbox reads where its artifacts are.
func (s *Service) shareFiles(id, label string, req request) error {
	if !req.sharesFiles {
		return nil
	}
	if err := s.sessions.SetSessionFilesKey(id, s.sessions.SessionFilesKey(req.fromID)); err != nil {
		return fmt.Errorf("session %q is open, but it could not share its caller's files: %w", label, err)
	}
	return nil
}

// Restart starts session id's agent again on its own conversation, as the
// window does on a resume it accepted: a chat opens on it, and a terminal
// resumes it while the provider still holds it, else starts it empty.
func (s *Service) Restart(ctx context.Context, id string) error {
	projects, err := s.sessions.LoadState(ctx, api.None{})
	if err != nil {
		return fmt.Errorf("read the workspace: %w", err)
	}
	found, ok := sessionByID(projects, id)
	if !ok {
		return fmt.Errorf("no open session %q", id)
	}
	if s.chat != nil && s.chat.Drawn(id) {
		return s.chat.Open(ctx, id)
	}
	cwd := found.session.Path
	if cwd == "" {
		cwd = found.project.Path
	}
	resume := found.session.ProviderSessionID
	if !s.term.Resumable(found.session.Kind, resume, cwd) {
		resume = ""
	}
	_, err = s.term.Start(ctx, api.StartOptions{
		ID: id, ProjectID: found.project.ID, Cwd: cwd, Kind: found.session.Kind, Resume: resume, Cols: startCols, Rows: startRows,
	})
	return err
}

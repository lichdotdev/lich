package servers

import (
	"context"
	"errors"

	"github.com/lichdotdev/lich/api"
)

// List is every server with its connection, in the order they were added.
func (s *Service) List(_ context.Context, _ api.None) ([]api.Server, error) {
	return s.list()
}

// Save writes a server, a new one when opts.ID is empty. A connection already
// up keeps the destination it was dialed with until it is connected again.
func (s *Service) Save(_ context.Context, opts api.SaveServerOptions) (api.Server, error) {
	return s.save(opts)
}

// Delete forgets a server, disconnecting it first; lich on it keeps running.
func (s *Service) Delete(_ context.Context, opts api.ServerIDOptions) (api.None, error) {
	return api.None{}, s.delete(opts.ID)
}

// Connect brings a server's connection up; see connect.
func (s *Service) Connect(_ context.Context, opts api.ServerIDOptions) (api.ServerConnection, error) {
	return s.connect(opts.ID)
}

// Disconnect ends a server's connection and leaves lich running there. lich
// starting again leaves it disconnected.
func (s *Service) Disconnect(_ context.Context, opts api.ServerIDOptions) (api.None, error) {
	s.disconnect(opts.ID)
	return api.None{}, s.store.ServerLeft(opts.ID)
}

// Stop quits lich on a server, and every session it runs; see stop. lich
// starting again leaves it disconnected.
func (s *Service) Stop(_ context.Context, opts api.ServerIDOptions) (api.None, error) {
	return api.None{}, errors.Join(s.stop(opts.ID), s.store.ServerLeft(opts.ID))
}

// Update replaces the lich of another version running on a server, ending
// its sessions, and connects; see update.
func (s *Service) Update(_ context.Context, opts api.ServerIDOptions) (api.ServerConnection, error) {
	return s.update(opts.ID)
}

// SSHHosts is the Host entries of ~/.ssh/config; see sshHosts.
func (s *Service) SSHHosts(_ context.Context, _ api.None) ([]api.SSHHost, error) {
	return s.sshHosts(), nil
}

// Ask puts a question ssh asks to the window and waits for the answer; see ask.
func (s *Service) Ask(ctx context.Context, opts api.ServerAskOptions) (api.ServerAnswer, error) {
	return s.ask(ctx, opts)
}

// Answer answers a question ssh asked.
func (s *Service) Answer(_ context.Context, opts api.AnswerServerOptions) (api.None, error) {
	return api.None{}, s.answerQuestion(opts)
}

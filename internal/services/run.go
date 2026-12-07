package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/terminal"
)

// start runs service id in its project's directory. One already running or
// stopping is left alone. A command that cannot be started at all fails the
// service with the reason on its console, as well as returning it.
func (s *Service) start(id string) error {
	c, err := s.config(id)
	if err != nil {
		return err
	}
	cwd := s.store.ProjectPath(c.ProjectID)
	if cwd == "" {
		return fmt.Errorf("the project of service %q is gone", c.Name)
	}
	s.mu.Lock()
	r, ok := s.runs[id]
	if !ok {
		r = &run{}
		s.runs[id] = r
	}
	if r.state == api.ServiceRunning || r.state == api.ServiceStopping {
		s.mu.Unlock()
		return nil
	}
	r.gen++
	gen := r.gen
	*r = run{gen: gen, state: api.ServiceRunning, startedAt: s.now()}
	s.mu.Unlock()

	err = s.term.StartService(terminal.ServiceCommand{
		ID: terminalPrefix + id, ProjectID: c.ProjectID, Cwd: cwd, Line: c.Command,
		Interrupted: func() { s.stopAsked(id, gen) },
		Exited:      func(code int, tail []byte) { s.exited(id, gen, code, tail) },
		Printed:     func(chunk []byte) { s.printed(id, gen, chunk) },
	})
	if err != nil {
		s.mu.Lock()
		if r.gen == gen {
			r.state, r.stoppedAt, r.tail = api.ServiceFailed, s.now(), []byte(err.Error()+"\r\n")
		}
		s.signal()
		s.mu.Unlock()
		s.publish()
		return err
	}
	s.mu.Lock()
	s.signal()
	s.mu.Unlock()
	s.publish()
	return nil
}

// stop asks service id to stop the way Ctrl+C at its console does, and leaves
// it stopping until it exits; how long that takes is the command's to decide.
func (s *Service) stop(id string) error {
	return s.halt(id, s.term.InterruptService)
}

// forceStop kills service id without waiting for it to agree: what a command
// that ignores Stop, or takes too long over it, is left with.
func (s *Service) forceStop(id string) error {
	return s.halt(id, func(tid string) error {
		s.term.KillService(tid)
		return nil
	})
}

func (s *Service) halt(id string, end func(terminalID string) error) error {
	s.mu.Lock()
	r := s.runs[id]
	if r == nil || (r.state != api.ServiceRunning && r.state != api.ServiceStopping) {
		s.mu.Unlock()
		return nil
	}
	r.state, r.stopAsked = api.ServiceStopping, true
	s.signal()
	s.mu.Unlock()
	s.publish()
	return end(terminalPrefix + id)
}

// restart stops service id and starts it again once it exited, or starts it
// when it is not running.
func (s *Service) restart(id string) error {
	s.mu.Lock()
	r := s.runs[id]
	running := r != nil && (r.state == api.ServiceRunning || r.state == api.ServiceStopping)
	if running {
		r.restart = true
	}
	s.mu.Unlock()
	if !running {
		return s.start(id)
	}
	return s.stop(id)
}

// startAll starts every service of projectID that is not running.
func (s *Service) startAll(projectID string) error {
	return s.eachOf(projectID, s.start)
}

// stopAll stops every service of projectID that is running.
func (s *Service) stopAll(projectID string) error {
	return s.eachOf(projectID, s.stop)
}

func (s *Service) eachOf(projectID string, fn func(id string) error) error {
	configs, err := s.store.Services()
	if err != nil {
		return err
	}
	var errs []error
	for _, c := range configs {
		if c.ProjectID == projectID {
			errs = append(errs, fn(c.ID))
		}
	}
	return errors.Join(errs...)
}

// output is what service id printed last, kept from the moment its last run
// exited; nil while it runs (its console is live on /ws then) or before it
// ever ran.
func (s *Service) output(id string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[id]
	if r == nil || r.state == api.ServiceRunning || r.state == api.ServiceStopping {
		return nil
	}
	return r.tail
}

// liveOutput is what service id has printed so far in the run still going;
// nil when it is not running.
func (s *Service) liveOutput(id string) []byte {
	if !s.up(id) {
		return nil
	}
	return s.term.ServiceOutput(terminalPrefix + id)
}

// Running is every service whose process is up, stopping ones included.
func (s *Service) Running() []api.Service {
	list, err := s.list()
	if err != nil {
		slog.Warn("services: read the running ones", "err", err)
		return nil
	}
	var out []api.Service
	for _, v := range list {
		if v.State == api.ServiceRunning || v.State == api.ServiceStopping {
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) stopAsked(id string, gen int) {
	s.mu.Lock()
	r := s.runs[id]
	if r == nil || r.gen != gen || r.state != api.ServiceRunning {
		s.mu.Unlock()
		return
	}
	r.state, r.stopAsked = api.ServiceStopping, true
	s.signal()
	s.mu.Unlock()
	s.publish()
}

func (s *Service) exited(id string, gen, code int, tail []byte) {
	s.mu.Lock()
	r := s.runs[id]
	if r == nil || r.gen != gen {
		s.mu.Unlock()
		return
	}
	r.stoppedAt, r.tail = s.now(), tail
	if code >= 0 {
		r.code = &code
	}
	r.state = api.ServiceFailed
	if r.stopAsked || code == 0 {
		r.state = api.ServiceStopped
	}
	again := r.restart
	r.restart = false
	s.signal()
	s.mu.Unlock()
	s.publish()
	if again {
		if err := s.start(id); err != nil {
			slog.Warn("services: restart", "service", id, "err", err)
		}
	}
}

// signal wakes whoever waits on a state change. Called with mu held.
func (s *Service) signal() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// restartRunningKey is the global setting an outgoing lich leaves its running
// services under for its successor. Empty means no record; a record with none
// running is "[]", so the successor can tell one from the other while it waits.
const restartRunningKey = "services.restartRunning"

const (
	// RestartWaitMargin is what a successor adds to the outgoing lich's stop
	// grace before giving up on its record: the kill after the grace, and the
	// write that follows it.
	RestartWaitMargin = killWait + 5*time.Second
	restartPoll       = 100 * time.Millisecond
)

// Boot is a plain launch: it starts the services saved to start with lich whose
// project has a tab open, and drops a record no successor consumed, which must
// not start anything at this later launch. One that fails to start is logged
// and shown failed; it does not hold up the others.
func (s *Service) Boot() {
	s.writeRestartRecord("")
	s.startAtBoot(nil)
}

// BootAfterRestart is the boot of a restart's successor. The outgoing lich has
// freed the port but is still stopping its services, so a second copy started
// now would lose the fight for whatever they hold: everything waits for its
// record, written once they are down.
func (s *Service) BootAfterRestart(wait time.Duration) {
	go func() { s.startAtBoot(s.takeRestartRecord(wait)) }()
}

func (s *Service) startAtBoot(wasRunning []string) {
	configs, err := s.store.Services()
	if err != nil {
		slog.Warn("services: read at boot", "err", err)
		return
	}
	for _, c := range configs {
		if (c.StartWithLich || slices.Contains(wasRunning, c.ID)) && s.store.ProjectOpen(c.ProjectID) {
			s.startWithLich(c)
		}
	}
}

// takeRestartRecord waits up to limit for the outgoing lich's record and clears
// it. Past limit it returns nil: a lich that crashed on its way out wrote none.
func (s *Service) takeRestartRecord(limit time.Duration) []string {
	deadline := time.After(limit)
	for {
		raw, err := s.store.GetSetting(context.Background(), api.GetSettingOptions{Key: restartRunningKey})
		if err != nil {
			slog.Warn("services: read the restart record", "err", err)
			return nil
		}
		if raw != "" {
			s.writeRestartRecord("")
			var ids []string
			if err := json.Unmarshal([]byte(raw), &ids); err != nil {
				slog.Warn("services: parse the restart record", "err", err)
			}
			return ids
		}
		select {
		case <-deadline:
			return nil
		case <-time.After(restartPoll):
		}
	}
}

func (s *Service) writeRestartRecord(value string) {
	if _, err := s.store.SetSetting(context.Background(), api.SetSettingOptions{Key: restartRunningKey, Value: value}); err != nil {
		slog.Warn("services: write the restart record", "err", err)
	}
}

func (s *Service) startWithLich(c api.ServiceConfig) {
	if err := s.start(c.ID); err != nil {
		slog.Warn("services: start with lich", "service", c.Name, "err", err)
	}
}

// ProjectChanged follows the project list (store.SetProjectChanged): a project
// opened, or reopened, starts its services saved to start with lich, and one
// closed stops all of its services, off the caller's goroutine either way,
// since a stop can take grace to finish.
func (s *Service) ProjectChanged(name string, data any) {
	switch name {
	case api.ProjectAddedEvent.Name:
		if p, ok := data.(api.ProjectAdded); ok {
			go s.startProject(p.ID)
		}
	case api.ProjectClosedEvent.Name:
		if p, ok := data.(api.ProjectClosed); ok {
			go s.stopProject(p.ID, ProjectCloseGrace)
		}
	}
}

// ProjectCloseGrace is how long closing a project's tab waits for its
// services to stop on their own before killing them: Docker's own stop
// timeout, `docker compose up` being the service this is most often.
const ProjectCloseGrace = 10 * time.Second

func (s *Service) startProject(projectID string) {
	configs, err := s.store.Services()
	if err != nil {
		slog.Warn("services: read for an opened project", "err", err)
		return
	}
	for _, c := range configs {
		if c.ProjectID == projectID && c.StartWithLich {
			s.startWithLich(c)
		}
	}
}

func (s *Service) stopProject(projectID string, grace time.Duration) {
	var ids []string
	for _, v := range s.Running() {
		if v.ProjectID == projectID {
			ids = append(ids, v.ID)
		}
	}
	s.stopAndKill(ids, grace)
}

// Shutdown stops every running service on lich's way out: asked first, then
// killed once grace is up, and waited for at most a few seconds more so no
// process outlives the backend that started it.
func (s *Service) Shutdown(grace time.Duration) {
	var ids []string
	for _, v := range s.Running() {
		ids = append(ids, v.ID)
	}
	s.stopAndKill(ids, grace)
}

// ShutdownForRestart is Shutdown with a successor on its way: what is running
// now is recorded once it is all down, which is what the successor waits on. A
// service already stopping was on its way out by the user's hand, so it stays
// out of the record.
func (s *Service) ShutdownForRestart(grace time.Duration) {
	ids := []string{}
	for _, v := range s.Running() {
		if v.State == api.ServiceRunning {
			ids = append(ids, v.ID)
		}
	}
	s.Shutdown(grace)
	raw, err := json.Marshal(ids)
	if err != nil {
		slog.Warn("services: encode the restart record", "err", err)
		return
	}
	s.writeRestartRecord(string(raw))
}

// stopAndKill asks services ids to stop, kills the ones still up once grace
// is over, and waits killWait more for those.
func (s *Service) stopAndKill(ids []string, grace time.Duration) {
	for _, id := range ids {
		if err := s.stop(id); err != nil {
			slog.Warn("services: stop", "service", id, "err", err)
		}
	}
	if s.waitDown(ids, grace) {
		return
	}
	for _, id := range ids {
		if s.up(id) {
			slog.Warn("services: killed after the grace", "service", id, "grace", grace)
			_ = s.forceStop(id)
		}
	}
	if !s.waitDown(ids, killWait) {
		slog.Warn("services: still running after the kill", "count", len(ids))
	}
}

// killWait bounds the wait for a killed service: ptyHandle.Close sends SIGTERM,
// then SIGKILL after its own grace, and that is all it takes.
const killWait = 5 * time.Second

func (s *Service) up(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[id]
	return r != nil && (r.state == api.ServiceRunning || r.state == api.ServiceStopping)
}

// waitDown waits until none of ids is up, at most limit, and reports whether
// they all went down.
func (s *Service) waitDown(ids []string, limit time.Duration) bool {
	deadline := time.After(limit)
	for {
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		if !slices.ContainsFunc(ids, s.up) {
			return true
		}
		select {
		case <-changed:
		case <-deadline:
			return false
		}
	}
}

// StopRunning asks every running service, of every project, to stop.
func (s *Service) StopRunning() {
	for _, v := range s.Running() {
		if err := s.stop(v.ID); err != nil {
			slog.Warn("services: stop", "service", v.Name, "err", err)
		}
	}
}

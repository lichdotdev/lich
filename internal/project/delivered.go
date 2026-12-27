package project

import (
	"context"
	"log/slog"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// A channel keeps the merged pull requests of the sessions its members opened.
// Every read of an open one is written down with its channel, so a merge made
// seconds before the session and its worktree go is still asked for, by URL,
// from the project's own directory.

// deliveryStore keeps the channels' deliveries; main wires the workspace store.
type deliveryStore interface {
	TrackCheckoutDelivery(path string, d api.ChannelDelivery) error
	TrackSessionDelivery(session string, d api.ChannelDelivery) error
	SettleDelivery(url string, mergedAt int64) (bool, error)
	DropFollowedDelivery(url string) error
	UntrackDelivery(session, url string) (bool, error)
	FollowedDeliveries(sessions ...string) (map[string]string, error)
	ChannelDeliveries() ([]api.ChannelDelivery, error)
}

// SetDeliveries wires where the channels' deliveries are kept.
func (s *Service) SetDeliveries(store deliveryStore) { s.deliveries = store }

// ChannelDeliveries is every merged pull request the channels keep.
func (s *Service) ChannelDeliveries(_ context.Context, _ api.None) ([]api.ChannelDelivery, error) {
	if s.deliveries == nil {
		return []api.ChannelDelivery{}, nil
	}
	return s.deliveries.ChannelDeliveries()
}

// EmitDeliveries announces the channels' deliveries as they stand.
func (s *Service) EmitDeliveries() {
	if s.emit == nil {
		return
	}
	list, err := s.ChannelDeliveries(context.Background(), api.None{})
	if err != nil {
		slog.Warn("channel deliveries: list", "err", err)
		return
	}
	events.Send(s.emit, api.ChannelDeliveriesEvent, list)
}

// FollowClosedSessions asks the forge at once, behind the close, for what was
// followed for sessions.
func (s *Service) FollowClosedSessions(sessions []string) {
	if len(sessions) > 0 {
		go s.followDeliveries(sessions...)
	}
}

// followDeliveries reads every pull request followed for a session no longer
// open, or only those of sessions. A failed read is not an answer: the row
// stays for the watch's next tick.
func (s *Service) followDeliveries(sessions ...string) {
	if s.deliveries == nil {
		return
	}
	followed, err := s.deliveries.FollowedDeliveries(sessions...)
	if err != nil {
		slog.Warn("channel deliveries: list the followed", "err", err)
		return
	}
	for url, dir := range followed {
		ref, err := parsePRRef(url)
		if err != nil {
			slog.Warn("channel deliveries: read a URL", "url", url, "err", err)
			continue
		}
		pr, _, err := s.readLinkedPR(dir, ref)
		if err != nil {
			slog.Debug("channel deliveries: read a pull request", "url", url, "err", err)
			continue
		}
		s.deliveryRead(pr, nil)
	}
}

// branchDeliveryRead takes a read of the branch at path.
func (s *Service) branchDeliveryRead(path string, pr *PullRequest) {
	s.deliveryRead(pr, func(d api.ChannelDelivery) error {
		d.Forge, d.Here = s.forgeOf(path).kind(), true
		return s.deliveries.TrackCheckoutDelivery(path, d)
	})
}

// linkDeliveryRead takes a read of a pull request linked to a session.
func (s *Service) linkDeliveryRead(l api.SessionPullRequest) {
	s.deliveryRead(l.PR, func(d api.ChannelDelivery) error {
		d.Forge, d.Here = l.Forge, l.Here
		return s.deliveries.TrackSessionDelivery(l.Session, d)
	})
}

// deliveryRead applies one read of pr: an open one is followed through track,
// which is nil for a row already followed; a merge settles every channel
// following it; closed without one, it is forgotten.
func (s *Service) deliveryRead(pr *PullRequest, track func(api.ChannelDelivery) error) {
	if s.deliveries == nil || pr == nil {
		return
	}
	var err error
	settled := false
	switch {
	case pr.State == prOpen && track != nil:
		err = track(api.ChannelDelivery{URL: pr.URL, Number: pr.Number, Title: pr.Title, Base: pr.BaseRefName})
	case pr.State == prMerged:
		settled, err = s.deliveries.SettleDelivery(pr.URL, mergeTime(pr))
	case pr.State == prClosed:
		err = s.deliveries.DropFollowedDelivery(pr.URL)
	}
	if err != nil {
		slog.Warn("channel deliveries: keep a read", "url", pr.URL, "err", err)
	}
	if settled {
		s.EmitDeliveries()
	}
}

// untrackDelivery forgets a pull request the person unlinked from a session.
func (s *Service) untrackDelivery(session, url string) {
	if s.deliveries == nil {
		return
	}
	had, err := s.deliveries.UntrackDelivery(session, url)
	if err != nil {
		slog.Warn("channel deliveries: forget an unlinked one", "url", url, "err", err)
		return
	}
	if had {
		s.EmitDeliveries()
	}
}

// mergeTime is when the forge says pr merged, now when it does not say.
func mergeTime(pr *PullRequest) int64 {
	if at, err := time.Parse(time.RFC3339, pr.MergedAt); err == nil {
		return at.UnixMilli()
	}
	return time.Now().UnixMilli()
}

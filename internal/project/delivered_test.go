package project

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/store"
)

const deliveryURL = "https://github.com/o/r/pull/7"

func deliveryPR(state, mergedAt string) []byte {
	return fmt.Appendf(nil, `{"number":7,"url":%q,"title":"Banner","state":%q,"baseRefName":"main","mergedAt":%q}`,
		deliveryURL, state, mergedAt)
}

var (
	deliveryOpen   = deliveryPR("OPEN", "")
	deliveryMerged = deliveryPR("MERGED", "2026-12-26T10:00:00Z")
	deliveryShut   = deliveryPR("CLOSED", "")
)

// deliveryRig is a project with a channel whose member "atlas" talks from
// "seat", which opened the session "kid" in the checkout at /wt.
type deliveryRig struct {
	db      *store.Service
	s       *Service
	gh      *fakeGH
	emitted *[][]api.ChannelDelivery
	shut    *[]string
}

func newDeliveryRig(t *testing.T) *deliveryRig {
	t.Helper()
	root := t.TempDir()
	// The three of them redirect os.UserConfigDir on every OS.
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	t.Setenv("HOME", root)
	if dir, err := os.UserConfigDir(); err != nil || !strings.HasPrefix(dir, root) {
		t.Fatalf("config dir %q is outside the test's (%v)", dir, err)
	}
	r := &deliveryRig{gh: &fakeGH{}, shut: new([]string)}
	r.open(t)
	_, err := r.db.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/repo"})
	must(t, err)
	r.session(t, "atlas", "", "")
	r.session(t, "seat", "", "")
	r.session(t, "kid", "/wt", "seat")
	_, err = r.db.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "launch", Members: []string{"atlas"}})
	must(t, err)
	must(t, r.db.SetSeat("c1", "atlas", "seat"))
	return r
}

// open is a start of lich on the same disk.
func (r *deliveryRig) open(t *testing.T) {
	t.Helper()
	db, err := store.New()
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	r.db, r.s, r.emitted = db, withGH(r.gh), new([][]api.ChannelDelivery)
	r.s.SetDeliveries(db)
	r.s.SetSessionPullRequests(db)
	emitted := r.emitted
	r.s.SetEmit(func(name string, data any) {
		if name == api.ChannelDeliveriesEvent.Name {
			*emitted = append(*emitted, data.([]api.ChannelDelivery))
		}
	})
	shut := r.shut
	db.SetSessionsShut(func(ids []string) { *shut = append(*shut, ids...) })
}

func (r *deliveryRig) session(t *testing.T, id, path, origin string) {
	t.Helper()
	if path == "" {
		_, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{
			ProjectID: "p1", SessionID: id, Label: id, Kind: "claude", OriginID: origin,
		})
		must(t, err)
		return
	}
	_, err := r.db.AddSessionFrom(t.Context(), api.AddSessionFromOptions{
		ProjectID: "p1", SessionID: id, Label: id, Kind: "codex", Path: path, OriginID: origin,
	})
	must(t, err)
}

// read is one read of the branch at /wt answering out.
func (r *deliveryRig) read(out []byte) {
	r.gh.out, r.gh.err = out, nil
	r.s.recordBranchPR("/wt")
}

// close parks id and runs the read the close asks for, in the test's goroutine.
func (r *deliveryRig) close(t *testing.T, id string) {
	t.Helper()
	*r.shut = nil
	_, err := r.db.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: id})
	must(t, err)
	if len(*r.shut) > 0 {
		r.s.followDeliveries(*r.shut...)
	}
}

func (r *deliveryRig) delivered(t *testing.T) []api.ChannelDelivery {
	t.Helper()
	list, err := r.s.ChannelDeliveries(t.Context(), api.None{})
	must(t, err)
	return list
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestADeliveryMergedWhileItsSessionIsOpen(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	if got := r.delivered(t); len(got) != 0 {
		t.Fatalf("an open pull request is delivered: %+v", got)
	}
	r.read(deliveryMerged)
	want := api.ChannelDelivery{
		ChannelID: "c1", Forge: api.ForgeGitHub, Number: 7, Title: "Banner", URL: deliveryURL, Base: "main", Here: true,
		MemberID: "atlas", MemberLabel: "atlas", SessionID: "kid", SessionTitle: "kid", MergedAt: 1798279200000,
	}
	if got := r.delivered(t); len(got) != 1 || got[0] != want {
		t.Fatalf("delivered = %+v, want %+v", got, want)
	}
	if len(*r.emitted) != 1 {
		t.Fatalf("emitted %d times, want once", len(*r.emitted))
	}
	r.read(deliveryMerged)
	if len(*r.emitted) != 1 || len(r.delivered(t)) != 1 {
		t.Errorf("reading the same merge again changed something: %d events", len(*r.emitted))
	}
}

// The usual flow: merge, then close the session and remove its worktree before
// the watch reads again.
func TestADeliveryMergedSecondsBeforeItsSessionCloses(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	r.gh.out = deliveryMerged
	r.close(t, "kid")
	if got := r.delivered(t); len(got) != 1 || got[0].MergedAt == 0 {
		t.Fatalf("delivered = %+v, want the merge", got)
	}
	want := []string{"pr", "view", deliveryURL, "--json", prBadgeFields + prChecksField}
	if r.gh.dir != "/repo" || !slices.Equal(r.gh.args, want) {
		t.Errorf("asked %v in %q, want the URL from the project's folder", r.gh.args, r.gh.dir)
	}
}

func TestAPurgedSessionLeavesItsDelivery(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	r.gh.out = deliveryMerged
	_, err := r.db.PurgeWorktreeSessions(t.Context(), api.WorktreeSessionsOptions{ProjectID: "p1", Path: "/wt"})
	must(t, err)
	r.s.followDeliveries(*r.shut...)
	if got := r.delivered(t); len(got) != 1 || got[0].SessionTitle != "kid" {
		t.Fatalf("delivered = %+v, want the purged session's", got)
	}
}

func TestADeliveryMergedAfterItsSessionClosed(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	r.gh.out = deliveryOpen
	r.close(t, "kid")
	if got := r.delivered(t); len(got) != 0 {
		t.Fatalf("delivered = %+v while still open", got)
	}
	r.open(t) // a restart in between
	r.gh.out, r.gh.err = nil, errTest
	r.s.followDeliveries()
	r.gh.err = nil
	r.gh.out = []byte(`{}`)
	r.s.followDeliveries()
	r.gh.out = deliveryMerged
	r.s.followDeliveries()
	if got := r.delivered(t); len(got) != 1 {
		t.Fatalf("delivered = %+v, want it after the forge came back", got)
	}
	calls := r.gh.calls
	r.s.followDeliveries()
	if r.gh.calls != calls {
		t.Error("a delivered pull request is still asked for")
	}
}

func TestAPullRequestClosedWithoutAMergeIsNotDelivered(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	r.gh.out = deliveryShut
	r.close(t, "kid")
	calls := r.gh.calls
	r.s.followDeliveries()
	if r.gh.calls != calls || len(r.delivered(t)) != 0 {
		t.Errorf("delivered = %+v after %d more asks", r.delivered(t), r.gh.calls-calls)
	}
}

// Old merges are not brought in: only one seen open here is kept.
func TestAMergeNeverSeenOpenIsNotDelivered(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryMerged)
	if got := r.delivered(t); len(got) != 0 {
		t.Errorf("delivered = %+v", got)
	}
}

func TestTwoSessionsOnOnePullRequestAreOneDelivery(t *testing.T) {
	r := newDeliveryRig(t)
	r.session(t, "second", "/wt", "seat")
	r.read(deliveryOpen)
	r.read(deliveryOpen)
	r.read(deliveryMerged)
	if got := r.delivered(t); len(got) != 1 {
		t.Errorf("delivered = %+v, want one", got)
	}
}

func TestOnlyAChannelsSessionsDeliver(t *testing.T) {
	r := newDeliveryRig(t)
	r.session(t, "mine", "/other", "")
	r.gh.out = deliveryOpen
	r.s.recordBranchPR("/other")
	r.gh.out = deliveryMerged
	r.s.recordBranchPR("/other")
	if got := r.delivered(t); len(got) != 0 {
		t.Errorf("delivered = %+v for a session no channel opened", got)
	}
}

func TestADeliveryOutlivesItsMemberAndSeat(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	_, err := r.db.LeaveChannels("atlas")
	must(t, err)
	_, err = r.db.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "seat"})
	must(t, err)
	r.read(deliveryMerged)
	if got := r.delivered(t); len(got) != 1 || got[0].MemberLabel != "atlas" {
		t.Errorf("delivered = %+v, want the row still naming atlas", got)
	}
}

func TestDeletingTheChannelOrTheProjectTakesItsDeliveries(t *testing.T) {
	for name, drop := range map[string]func(*store.Service) error{
		"channel": func(db *store.Service) error { return db.DeleteChannel("c1") },
		"project": func(db *store.Service) error { return db.DeleteProject("p1") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newDeliveryRig(t)
			r.read(deliveryOpen)
			r.read(deliveryMerged)
			must(t, drop(r.db))
			if got := r.delivered(t); len(got) != 0 {
				t.Errorf("delivered = %+v", got)
			}
		})
	}
}

// A resumed session takes a new id, which its delivery follows.
func TestADeliveryFollowsItsSessionThroughAResume(t *testing.T) {
	r := newDeliveryRig(t)
	moved := 0
	r.db.SetDeliveriesMoved(func() { moved++ })
	r.read(deliveryOpen)
	r.read(deliveryMerged)
	r.close(t, "kid")
	_, err := r.db.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: "kid", NewSessionID: "kid2"})
	must(t, err)
	if got := r.delivered(t); len(got) != 1 || got[0].SessionID != "kid2" || moved != 1 {
		t.Errorf("delivered = %+v, moved %d times", got, moved)
	}
}

func TestAHandLinkedPullRequestIsDelivered(t *testing.T) {
	r := newDeliveryRig(t)
	r.gh.out = deliveryOpen
	_, err := r.s.LinkPullRequest(t.Context(), api.LinkPullRequestOptions{Session: "kid", Path: "/wt", Ref: deliveryURL})
	must(t, err)
	r.gh.out = deliveryMerged
	r.close(t, "kid")
	if got := r.delivered(t); len(got) != 1 || got[0].Here {
		t.Errorf("delivered = %+v, want the one linked by URL", got)
	}
}

func TestAnUnlinkedPullRequestIsNotDelivered(t *testing.T) {
	r := newDeliveryRig(t)
	r.read(deliveryOpen)
	_, err := r.s.UnlinkPullRequest(t.Context(), api.UnlinkPullRequestOptions{Session: "kid", URL: deliveryURL})
	must(t, err)
	r.read(deliveryOpen)
	r.read(deliveryMerged)
	if got := r.delivered(t); len(got) != 0 {
		t.Errorf("delivered = %+v after an unlink", got)
	}
}

func TestMergeTimeFallsBackToTheRead(t *testing.T) {
	t.Parallel()
	if got := mergeTime(&PullRequest{}); got == 0 {
		t.Error("a forge that says no time leaves the delivery unmerged")
	}
}

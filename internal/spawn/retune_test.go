package spawn

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// newRetuneService is newControlService with the chat on opus and high, where
// sonnet offers low and medium and tiny no effort at all.
func newRetuneService(t *testing.T) (*Service, *fakeChat) {
	t.Helper()
	svc, chat := newControlService(t)
	choices := func(ids ...string) (list []api.ChatChoice) {
		for _, id := range ids {
			list = append(list, api.ChatChoice{ID: id})
		}
		return list
	}
	effort := func(current string, ids ...string) api.ChatOption {
		return api.ChatOption{ID: "effort", Category: api.OptionEffort, Current: current, Choices: choices(ids...)}
	}
	model := api.ChatOption{ID: "model", Category: api.OptionModel, Current: "opus", Choices: choices("opus", "sonnet", "tiny", "fable")}
	chat.options = []api.ChatOption{model, effort("high", "low", "high")}
	chat.onSet = func(o api.ChatSetOptionOptions) {
		if o.OptionID == "effort" {
			chat.options[1].Current = o.Value
			return
		}
		model.Current = o.Value
		chat.options = map[string][]api.ChatOption{
			"sonnet": {model, effort("medium", "low", "medium")},
			"fable":  {model, effort("low", "low", "high")},
			"tiny":   {model},
		}[o.Value]
	}
	return svc, chat
}

// The model goes before the effort, which the new model offers; what the chat
// already runs on is not set again, and an effort nobody asked for is let go
// where the new model has none like it.
func TestRetuneSetsTheModelThenTheEffort(t *testing.T) {
	for _, tc := range []struct {
		name, model, effort string
		want                []string
	}{
		{"both", "sonnet", "low", []string{"set s2 model=sonnet", "set s2 effort=low"}},
		{"model only", "sonnet", "", []string{"set s2 model=sonnet"}},
		{"effort only", "", "low", []string{"set s2 effort=low"}},
		{"what it runs on", "opus", "high", nil},
		{"the effort it had, offered", "fable", "high", []string{"set s2 model=fable", "set s2 effort=high"}},
		{"the effort it had, not offered", "sonnet", "high", []string{"set s2 model=sonnet"}},
		{"the effort it had, none offered", "tiny", "high", []string{"set s2 model=tiny"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, chat := newRetuneService(t)
			if err := svc.Retune(t.Context(), "s2", tc.model, tc.effort); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(chat.calls, tc.want) {
				t.Errorf("chat got %q, want %q", chat.calls, tc.want)
			}
		})
	}
}

// A refusal comes back whole, and says so when the model changed before it.
func TestRetuneRefuses(t *testing.T) {
	busy := errors.New("the agent is working")
	for _, tc := range []struct {
		name, id, model, effort string
		chatErr                 error
		want                    string
		calls                   int
	}{
		{"a model it does not offer", "s2", "gpt", "low", nil, `offers no model "gpt"`, 0},
		{"a busy agent", "s2", "sonnet", "low", busy, busy.Error(), 1},
		{"an effort the new model lacks", "s2", "tiny", "low", nil, `"auth-fix" now runs on tiny, but its effort was not set`, 1},
		{"a terminal", "s4", "sonnet", "", nil, "runs in a terminal", 0},
		{"a session nobody has", "nope", "sonnet", "", nil, "no open session", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, chat := newRetuneService(t)
			chat.err = tc.chatErr
			err := svc.Retune(t.Context(), tc.id, tc.model, tc.effort)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Retune = %v, want %q", err, tc.want)
			}
			if len(chat.calls) != tc.calls {
				t.Errorf("chat got %q, want %d calls", chat.calls, tc.calls)
			}
		})
	}
}

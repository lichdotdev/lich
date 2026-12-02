package browser

import (
	"context"
	"errors"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// evalMax caps a script's answer, which lands whole in the agent's context:
// a page's state serialized runs to tens of thousands of tokens, and the
// script can pick the part it wants instead.
const evalMax = 2000

var errNoScript = errors.New("eval needs a script")

func (s *Service) Eval(_ context.Context, opts api.BrowserEvalOptions) (string, error) {
	if strings.TrimSpace(opts.Script) == "" {
		return "", errNoScript
	}
	var out string
	sess, err := s.drive(opts.ID, func(p Page, ctx context.Context) error {
		var err error
		out, err = p.Eval(ctx, opts.Script)
		return err
	})
	if err != nil {
		return "", err
	}
	s.agentActed(sess, api.BrowserAgentAct{})
	if r := []rune(out); len(r) > evalMax {
		return string(r[:evalMax]) + "…", nil
	}
	return out, nil
}

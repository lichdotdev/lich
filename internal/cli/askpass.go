package cli

import (
	"context"
	"fmt"

	"github.com/lichdotdev/lich/api"
)

// sshAskpass is the program ssh runs for a question while lich connects to a
// server (internal/servers): it hands the backend the question ssh passes as
// its one argument, and prints the answer for ssh to read. Hidden from the
// help, since nobody runs it by hand. The backend gives up on an unanswered
// question first; the call waits that long and the trip back.
func (c *client) sshAskpass(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("ssh-askpass takes the question ssh asks, and was given %d arguments", len(args))
	}
	answer, err := callMethod(context.Background(), c, api.ServersAsk,
		api.ServerAskOptions{Key: c.env("LICH_ASKPASS_KEY"), Prompt: args[0]}, api.ServerQuestionTimeout+callSlack)
	if err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, answer.Answer)
	return nil
}

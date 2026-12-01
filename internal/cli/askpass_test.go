package cli

import (
	"bytes"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestSSHAskpassPrintsTheAnswerTheBackendGives(t *testing.T) {
	f := newFakeLich(t, `{"answer":"hunter2"}`)
	var stdout, stderr bytes.Buffer
	env := func(key string) string {
		if key == "LICH_ASKPASS_KEY" {
			return "k1"
		}
		return f.env(key)
	}
	code := dispatch([]string{"ssh-askpass", "ana@devbox's password: "}, &client{env: env, stdout: &stdout, stderr: &stderr, running: noInstance})
	if code != 0 || stdout.String() != "hunter2\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0 and the answer on a line", code, stdout.String(), stderr.String())
	}
	call := f.only(t)
	opts := optionsOf[api.ServerAskOptions](t, call)
	if call.method != api.ServersAsk.Name || opts.Key != "k1" || opts.Prompt != "ana@devbox's password: " {
		t.Errorf("called %s with %+v; want %s with the key and the prompt", call.method, opts, api.ServersAsk.Name)
	}
}

func TestSSHAskpassFailsWhenTheQuestionIsRefused(t *testing.T) {
	f := newFakeLich(t, `{"error":"the question was refused"}`)
	f.status = 500
	var stdout, stderr bytes.Buffer
	code := dispatch([]string{"ssh-askpass", "Password: "}, &client{env: f.env, stdout: &stdout, stderr: &stderr, running: noInstance})
	if code != 1 || stdout.Len() != 0 {
		t.Errorf("exit %d, stdout %q; want 1 and nothing for ssh to read", code, stdout.String())
	}
}

func TestSSHAskpassTakesExactlyTheQuestion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"ssh-askpass"}, &client{env: func(string) string { return "" }, stdout: &stdout, stderr: &stderr}); code != 1 {
		t.Errorf("exit %d without a question, want 1", code)
	}
}

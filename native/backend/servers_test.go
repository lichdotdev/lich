package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestServerCallsSendTheirOptions(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, method, args string
		result             any
		call               func(c *Client) error
	}{
		{"Servers", "servers.List", ``, []Server{}, func(c *Client) error {
			_, err := c.Servers(ctx)
			return err
		}},
		{"SaveServer", "servers.Save", `{"id":"","name":"","destination":"devbox"}`, Server{}, func(c *Client) error {
			_, err := c.SaveServer(ctx, api.SaveServerOptions{Destination: "devbox"})
			return err
		}},
		{"ConnectServer", "servers.Connect", `{"id":"s"}`, api.ServerConnection{}, func(c *Client) error {
			return c.ConnectServer(ctx, "s")
		}},
		{"UpdateServer", "servers.Update", `{"id":"s"}`, api.ServerConnection{}, func(c *Client) error {
			return c.UpdateServer(ctx, "s")
		}},
		{"DisconnectServer", "servers.Disconnect", `{"id":"s"}`, nil, func(c *Client) error {
			return c.DisconnectServer(ctx, "s")
		}},
		{"StopServer", "servers.Stop", `{"id":"s"}`, nil, func(c *Client) error {
			return c.StopServer(ctx, "s")
		}},
		{"DeleteServer", "servers.Delete", `{"id":"s"}`, nil, func(c *Client) error {
			return c.DeleteServer(ctx, "s")
		}},
		{"SSHHosts", "servers.SSHHosts", ``, []SSHHost{}, func(c *Client) error {
			_, err := c.SSHHosts(ctx)
			return err
		}},
		{"AnswerServer", "servers.Answer", `{"id":"q","answer":"","cancel":true}`, nil, func(c *Client) error {
			return c.AnswerServer(ctx, api.AnswerServerOptions{ID: "q", Cancel: true})
		}},
		{"Folders", "project.Folders", `{"path":"~/src/"}`, Folders{}, func(c *Client) error {
			_, err := c.Folders(ctx, "~/src/")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := fakeBackend(t, func(method string, args []json.RawMessage) (any, int) {
				if method != tc.method || rawArgs(args) != tc.args {
					t.Errorf("got %s(%s), want %s(%s)", method, rawArgs(args), tc.method, tc.args)
				}
				return tc.result, http.StatusOK
			})
			if err := tc.call(c); err != nil {
				t.Fatal(err)
			}
		})
	}
}

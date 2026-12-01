package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type (
	Server  = api.Server
	SSHHost = api.SSHHost
	Folders = api.Folders
)

// Servers is every saved server with its connection.
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	return callMethod(ctx, c, api.ServersList, api.None{})
}

// SaveServer writes a server, a new one when opts.ID is "", and returns it
// as stored.
func (c *Client) SaveServer(ctx context.Context, opts api.SaveServerOptions) (Server, error) {
	return callMethod(ctx, c, api.ServersSave, opts)
}

// ConnectServer brings server id's connection up, returning once it is
// ready or failed; the servers event says where it is meanwhile.
func (c *Client) ConnectServer(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ServersConnect, api.ServerIDOptions{ID: id})
	return err
}

// UpdateServer replaces the lich of another version on server id, ending its
// sessions, and connects.
func (c *Client) UpdateServer(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ServersUpdate, api.ServerIDOptions{ID: id})
	return err
}

// DisconnectServer ends server id's connection; lich keeps running there.
func (c *Client) DisconnectServer(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ServersDisconnect, api.ServerIDOptions{ID: id})
	return err
}

// StopServer quits lich on server id, and every session it runs.
func (c *Client) StopServer(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ServersStop, api.ServerIDOptions{ID: id})
	return err
}

// DeleteServer forgets server id; lich keeps running there.
func (c *Client) DeleteServer(ctx context.Context, id string) error {
	_, err := callMethod(ctx, c, api.ServersDelete, api.ServerIDOptions{ID: id})
	return err
}

// SSHHosts is the Host entries of ~/.ssh/config.
func (c *Client) SSHHosts(ctx context.Context) ([]SSHHost, error) {
	return callMethod(ctx, c, api.ServersSSHHosts, api.None{})
}

// AnswerServer answers the question ssh asked, or refuses it.
func (c *Client) AnswerServer(ctx context.Context, opts api.AnswerServerOptions) error {
	_, err := callMethod(ctx, c, api.ServersAnswer, opts)
	return err
}

// Folders lists the folders in path on c's machine, "~" its home.
func (c *Client) Folders(ctx context.Context, path string) (Folders, error) {
	return callMethod(ctx, c, api.ProjectFolders, api.PathOptions{Path: path})
}

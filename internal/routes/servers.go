package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/servers"
)

// Servers exposes the remote servers as api declares them.
func Servers(d *rpc.Handler, s *servers.Service) {
	rpc.Handle(d, api.ServersList, s.List)
	rpc.Handle(d, api.ServersSave, s.Save)
	rpc.Handle(d, api.ServersDelete, s.Delete)
	rpc.Handle(d, api.ServersConnect, s.Connect)
	rpc.Handle(d, api.ServersDisconnect, s.Disconnect)
	rpc.Handle(d, api.ServersStop, s.Stop)
	rpc.Handle(d, api.ServersUpdate, s.Update)
	rpc.Handle(d, api.ServersSSHHosts, s.SSHHosts)
	rpc.Handle(d, api.ServersAsk, s.Ask)
	rpc.Handle(d, api.ServersAnswer, s.Answer)
}

package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/rpc"
)

// Relay exposes the relay service as api declares it. The hooks' state
// stream stays out: it arrives over /hook, and called here would act for
// another session.
func Relay(d *rpc.Handler, s *relay.Service) {
	rpc.Handle(d, api.RelayPeers, s.Peers)
	rpc.Handle(d, api.RelaySelf, s.Self)
	rpc.Handle(d, api.RelaySend, s.Send)
	rpc.Handle(d, api.RelaySendPrivate, s.SendPrivate)
	rpc.Handle(d, api.RelaySendSubagent, s.SendSubagent)
	rpc.Handle(d, api.RelayWait, s.Wait)
	rpc.Handle(d, api.RelayCollect, s.Collect)
	rpc.Handle(d, api.RelayCollectNow, s.CollectNow)
	rpc.Handle(d, api.RelayReply, s.Reply)
	rpc.Handle(d, api.RelayInsert, s.Insert)
	rpc.Handle(d, api.RelayFocus, s.Focus)
	rpc.Handle(d, api.RelayFocused, s.Focused)
	rpc.Handle(d, api.RelaySetShown, s.SetShown)
	rpc.Handle(d, api.RelayAnnounceMerge, s.AnnounceMerge)
	rpc.Handle(d, api.RelaySubmit, s.Submit)
	rpc.Handle(d, api.RelayRequest, s.Request)
	rpc.Handle(d, api.RelayRequestNow, s.RequestNow)
	rpc.Handle(d, api.RelaySetSchedule, s.SetSchedule)
	rpc.Handle(d, api.RelayScheduleSelf, s.ScheduleSelf)
}

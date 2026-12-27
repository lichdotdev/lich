package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/bots"
	"github.com/lichdotdev/lich/internal/rpc"
)

// Bots exposes bots, their routines and channels as api declares them.
func Bots(d *rpc.Handler, s *bots.Service) {
	rpc.Handle(d, api.BotsList, s.List)
	rpc.Handle(d, api.BotsSetRole, s.SetRole)
	rpc.Handle(d, api.BotsCatalog, s.Catalog)
	rpc.Handle(d, api.BotsSetUp, s.SetUp)
	rpc.Handle(d, api.BotsCheckEvents, s.CheckEvents)
	rpc.Handle(d, api.BotsSaveRoutine, s.SaveRoutine)
	rpc.Handle(d, api.BotsDeleteRoutine, s.DeleteRoutine)
	rpc.Handle(d, api.BotsSwitchRoutine, s.SwitchRoutine)
	rpc.Handle(d, api.BotsRunNow, s.RunNow)
	rpc.Handle(d, api.BotsRuns, s.Runs)
	rpc.Handle(d, api.BotsResume, s.Resume)
	rpc.Handle(d, api.BotsSetLimit, s.SetLimit)
	rpc.Handle(d, api.BotsSetSpendLimit, s.SetSpendLimit)
	rpc.Handle(d, api.BotsSetLook, s.SetLook)
	rpc.Handle(d, api.BotsFiles, s.Files)
	rpc.Handle(d, api.BotsSetMCP, s.SetMCP)
	rpc.Handle(d, api.BotsEnv, s.Env)
	rpc.Handle(d, api.BotsSetEnv, s.SetEnv)
	rpc.Handle(d, api.BotsDeleteEnv, s.DeleteEnv)
	rpc.Handle(d, api.BotsSetRuntime, s.SetRuntime)
	rpc.Handle(d, api.BotsHandOver, s.HandOver)
	rpc.Handle(d, api.BotsSetGit, s.SetGit)
	rpc.Handle(d, api.BotsMemoryDiff, s.MemoryDiff)
	rpc.Handle(d, api.BotsMarkMemorySeen, s.MarkMemorySeen)
	rpc.Handle(d, api.BotsQuiet, s.Quiet)
	rpc.Handle(d, api.BotsSetOwnRole, s.SetOwnRole)
	rpc.Handle(d, api.BotsOwnRoutines, s.OwnRoutines)
	rpc.Handle(d, api.BotsCreateOwn, s.CreateOwn)
	rpc.Handle(d, api.BotsSaveOwnRoutine, s.SaveOwnRoutine)
	rpc.Handle(d, api.BotsDeleteOwnRoutine, s.DeleteOwnRoutine)

	rpc.Handle(d, api.ChannelsList, s.ChannelList)
	rpc.Handle(d, api.ChannelsSave, s.SaveChannel)
	rpc.Handle(d, api.ChannelsDelete, s.DeleteChannel)
	rpc.Handle(d, api.ChannelsMessages, s.Messages)
	rpc.Handle(d, api.ChannelsPost, s.Post)
	rpc.Handle(d, api.ChannelsDiff, s.ChangeDiff)
	rpc.Handle(d, api.ChannelsMarkRead, s.MarkRead)
	rpc.Handle(d, api.ChannelsReorder, s.ReorderChannel)
	rpc.Handle(d, api.ChannelsEditMembers, s.EditChannelMembers)
	rpc.Handle(d, api.ChannelsEdit, s.EditChannel)
	rpc.Handle(d, api.ChannelsOwn, s.Own)
	rpc.Handle(d, api.ChannelsSend, s.Send)
	rpc.Handle(d, api.ChannelsRead, s.Read)
	rpc.Handle(d, api.ChannelsHandoff, s.Handoff)
	rpc.Handle(d, api.ChannelsCreateOwn, s.CreateOwnChannel)
	rpc.Handle(d, api.ChannelsEditOwn, s.EditOwnChannel)
}

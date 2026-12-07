package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/agentplugin"
	"github.com/lichdotdev/lich/internal/appupdate"
	"github.com/lichdotdev/lich/internal/artifact"
	"github.com/lichdotdev/lich/internal/drop"
	"github.com/lichdotdev/lich/internal/patchnotes"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/rpc"
)

// Drop exposes the drop service as api declares it. A dropped file's bytes
// arrive on /drop, outside the RPC's JSON envelope.
func Drop(d *rpc.Handler, s *drop.Service) {
	rpc.Handle(d, api.DropAttach, s.Attach)
}

// Artifact exposes the sessions' artifacts as api declares them.
func Artifact(d *rpc.Handler, s *artifact.Service) {
	rpc.Handle(d, api.ArtifactList, s.List)
	rpc.Handle(d, api.ArtifactAttach, s.Attach)
	rpc.Handle(d, api.ArtifactOpen, s.Open)
	rpc.Handle(d, api.ArtifactFolder, s.Folder)
}

// PatchNotes exposes the patch notes as api declares them.
func PatchNotes(d *rpc.Handler, s *patchnotes.Service) {
	rpc.Handle(d, api.PatchNotesCurrent, s.Current)
}

// AppUpdate exposes the app update service as api declares it.
func AppUpdate(d *rpc.Handler, s *appupdate.Service) {
	rpc.Handle(d, api.AppUpdateGetStatus, s.Status)
	rpc.Handle(d, api.AppUpdateApply, s.Apply)
}

// AgentPlugin exposes the lich plugin's state, and a retry of what failed, as
// api declares it.
func AgentPlugin(d *rpc.Handler, s *agentplugin.Service) {
	rpc.Handle(d, api.AgentPluginStatus, s.Status)
	rpc.Handle(d, api.AgentPluginProblem, s.Problem)
	rpc.Handle(d, api.AgentPluginRetry, s.Retry)
}

// Providers exposes provider detection as api declares it.
func Providers(d *rpc.Handler, s *providers.Service) {
	rpc.Handle(d, api.ProvidersDetect, s.Detect)
	rpc.Handle(d, api.ProvidersOnPath, s.OnPath)
	rpc.Handle(d, api.ProvidersRefreshPath, s.RefreshPath)
	rpc.Handle(d, api.ProvidersVerify, s.Verify)
	rpc.Handle(d, api.ProvidersToolInstall, s.ToolInstall)
	rpc.Handle(d, api.ProvidersVersion, s.Version)
	rpc.Handle(d, api.ProvidersInstall, s.Install)
}

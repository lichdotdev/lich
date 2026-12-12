package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/browser"
	"github.com/lichdotdev/lich/internal/rpc"
)

// Browser exposes the session browser as api declares it. Cleanup and
// CloseOwnedBy stay out: one ends every browser this process started, the
// other runs when the session that owns one is closed.
func Browser(d *rpc.Handler, s *browser.Service) {
	rpc.Handle(d, api.BrowserShow, s.Show)
	rpc.Handle(d, api.BrowserOpen, s.OpenURL)
	rpc.Handle(d, api.BrowserInfo, s.Read)
	rpc.Handle(d, api.BrowserClick, s.ClickAt)
	rpc.Handle(d, api.BrowserType, s.TypeText)
	rpc.Handle(d, api.BrowserPress, s.PressKey)
	rpc.Handle(d, api.BrowserScreenshot, s.Capture)
	rpc.Handle(d, api.BrowserNavigate, s.Go)
	rpc.Handle(d, api.BrowserReload, s.ReloadPage)
	rpc.Handle(d, api.BrowserBack, s.GoBack)
	rpc.Handle(d, api.BrowserForward, s.GoForward)
	rpc.Handle(d, api.BrowserScroll, s.ScrollBy)
	rpc.Handle(d, api.BrowserEval, s.Eval)
	rpc.Handle(d, api.BrowserList, s.Handles)
	rpc.Handle(d, api.BrowserClose, s.CloseOne)
	rpc.Handle(d, api.BrowserAnswerDialog, s.AnswerDialog)
	rpc.Handle(d, api.BrowserRunning, s.RunningStates)
	rpc.Handle(d, api.BrowserAttach, s.AttachView)
	rpc.Handle(d, api.BrowserDetach, s.DetachView)
	rpc.Handle(d, api.BrowserWindow, s.Window)
	rpc.Handle(d, api.BrowserIcon, s.Icon)
	rpc.Handle(d, api.BrowserResize, s.ResizeView)
	rpc.Handle(d, api.BrowserKeep, s.KeepIdle)
	rpc.Handle(d, api.BrowserDefaultView, s.DefaultView)
	rpc.Handle(d, api.BrowserNewTabPage, s.NewTabPage)
	rpc.Handle(d, api.BrowserMouse, s.MouseInput)
	rpc.Handle(d, api.BrowserKey, s.KeyInput)
	rpc.Handle(d, api.BrowserText, s.TextInput)
	rpc.Handle(d, api.BrowserNav, s.NavView)
	rpc.Handle(d, api.BrowserTabNav, s.TabView)
	rpc.Handle(d, api.BrowserDevTools, s.DevToolsView)
	rpc.Handle(d, api.BrowserTabs, s.ListTabs)
	rpc.Handle(d, api.BrowserTabAction, s.ActOnTab)
	rpc.Handle(d, api.BrowserAnswer, s.Answer)
	rpc.Handle(d, api.BrowserSelection, s.SelectedText)
	rpc.Handle(d, api.BrowserElementAt, s.ElementAtPoint)
	rpc.Handle(d, api.BrowserLocate, s.LocateElements)
	rpc.Handle(d, api.BrowserDraw, s.Draw)
	rpc.Handle(d, api.BrowserSnapshot, s.Snapshot)
	rpc.Handle(d, api.BrowserLoginsOf, s.LoginsOf)
	rpc.Handle(d, api.BrowserKeepLogins, s.KeepLogins)
	rpc.Handle(d, api.BrowserForgetLogins, s.ForgetLogins)
	rpc.Handle(d, api.BrowserDeleteLogins, s.DeleteLogins)
}

package api

var (
	BrowserShow = define[SessionIDOptions, BrowserHandle]("browser.Show")
	BrowserOpen = define[BrowserOpenOptions, BrowserHandle]("browser.Open")
	BrowserInfo = define[BrowserInfoOptions, BrowserPageInfo]("browser.Info")
	// Click and Press answer with the page as it stands after them, so an
	// agent reads what its action did without a browser.Info of its own. Type
	// does not: typing into a field seldom changes the page, and a page per
	// field filled cost a fifth of a session's page text (measured
	// 2026-10-26).
	BrowserClick      = define[BrowserClickOptions, BrowserPageInfo]("browser.Click")
	BrowserType       = define[BrowserTypeOptions, None]("browser.Type")
	BrowserPress      = define[BrowserPressOptions, BrowserPageInfo]("browser.Press")
	BrowserScreenshot = define[BrowserScreenshotOptions, string]("browser.Screenshot")
	BrowserNavigate   = define[BrowserOpenOptions, BrowserHandle]("browser.Navigate")
	BrowserReload     = define[SessionIDOptions, None]("browser.Reload")
	BrowserBack       = define[SessionIDOptions, None]("browser.Back")
	BrowserForward    = define[SessionIDOptions, None]("browser.Forward")
	BrowserScroll     = define[BrowserScrollOptions, None]("browser.Scroll")
	BrowserList       = define[SessionIDOptions, []BrowserHandle]("browser.List")
	BrowserClose      = define[SessionIDOptions, None]("browser.Close")

	// BrowserEval runs the agent's script in the page and answers with its
	// value: a string as it is, anything else as JSON.
	BrowserEval = define[BrowserEvalOptions, string]("browser.Eval")

	// BrowserTabs lists the browser's tabs; BrowserTabAction is the agent
	// opening, selecting or closing one, answered with the page then in front.
	BrowserTabs      = define[SessionIDOptions, []BrowserTab]("browser.Tabs")
	BrowserTabAction = define[BrowserTabOptions, BrowserPageInfo]("browser.TabAction")
	// BrowserAnswerDialog answers the JavaScript dialog the page holds open,
	// and answers with the page as it stands after it.
	BrowserAnswerDialog = define[BrowserDialogOptions, BrowserPageInfo]("browser.AnswerDialog")

	// The window's side: a pane that shows a session's page and passes the
	// person's input to it, beside the agent driving the same page.
	BrowserRunning = define[None, []BrowserState]("browser.Running")
	BrowserAttach  = define[BrowserViewOptions, BrowserHandle]("browser.Attach")
	BrowserDetach  = define[SessionIDOptions, None]("browser.Detach")
	BrowserResize  = define[BrowserViewOptions, None]("browser.Resize")
	// BrowserKeep answers BrowserState.Idle with keep: the browser stays and
	// is asked about again after another idle window. browser.Close answers
	// it with close.
	BrowserKeep = define[SessionIDOptions, None]("browser.Keep")
	// BrowserDefaultView is the window's size, which a page no pane shows
	// lays out at.
	BrowserDefaultView = define[BrowserDefaultViewOptions, None]("browser.DefaultView")
	// BrowserNewTabPage is the window handing over what the new-tab page is
	// drawn with: its theme and its words, the only ones that know them.
	BrowserNewTabPage = define[BrowserNewTabPageOptions, None]("browser.NewTabPage")
	BrowserMouse      = define[BrowserMouseOptions, None]("browser.Mouse")
	BrowserKey        = define[BrowserKeyOptions, None]("browser.Key")
	BrowserText       = define[BrowserTextOptions, None]("browser.Text")
	BrowserNav        = define[BrowserNavOptions, None]("browser.Nav")
	// BrowserTabNav is the person opening, selecting or closing a tab in the
	// pane, the window's side of BrowserTabAction.
	BrowserTabNav = define[BrowserTabOptions, None]("browser.TabNav")
	// BrowserWindow is the window's X window, which lich-browser's pages sit
	// in, and zero before the window closes it.
	BrowserWindow = define[BrowserWindowOptions, None]("browser.Window")
	// BrowserIcon is the PNG a BrowserTab's Icon names.
	BrowserIcon = define[BrowserIconOptions, []byte]("browser.Icon")
	// BrowserDevTools is the person opening the engine's DevTools for the front
	// tab in the pane, as a tab of its own, or selecting it when it is open.
	// The agent never sees that tab.
	BrowserDevTools = define[SessionIDOptions, None]("browser.DevTools")
	// BrowserAnswer is the person answering the page's open dialog in the
	// pane, the window's side of BrowserAnswerDialog.
	BrowserAnswer = define[BrowserDialogOptions, None]("browser.Answer")
	// BrowserSelection is the text selected in the page, which the pane
	// copies to the system clipboard: the headless browser's own clipboard
	// is not the person's.
	BrowserSelection = define[SessionIDOptions, string]("browser.Selection")
	// BrowserElementAt is the element under a point of the page, for a note
	// the person leaves on it; BrowserLocate is where noted elements stand
	// now, after the page scrolled or changed.
	BrowserElementAt = define[BrowserPointOptions, BrowserElement]("browser.ElementAt")
	BrowserLocate    = define[BrowserLocateOptions, []BrowserRect]("browser.Locate")
	// BrowserDraw is the window drawing its layer over a page lich-browser
	// shows in it: the notes, the sketch and the agent's cursor, which the
	// window cannot draw over another process's window. A newer drawing
	// takes the place of one the page has not run yet. It is never the
	// agent's: no turn, no act.
	BrowserDraw = define[BrowserDrawOptions, None]("browser.Draw")
	// BrowserSnapshot is the PNG of what such a page shows, the window's
	// layer left out, for the sketch's picture.
	BrowserSnapshot = define[SessionIDOptions, []byte]("browser.Snapshot")
	// BrowserLoginsOf is what a project's pages keep between one browser and
	// the next. BrowserKeepLogins has the pages opened from then on keep it;
	// BrowserForgetLogins stops that and deletes what was kept, and
	// BrowserDeleteLogins only deletes. The last two fail when anything may
	// be left on disk, and change nothing else then.
	BrowserLoginsOf     = define[ProjectIDOptions, BrowserLogins]("browser.Logins")
	BrowserKeepLogins   = define[ProjectIDOptions, None]("browser.KeepLogins")
	BrowserForgetLogins = define[ProjectIDOptions, None]("browser.ForgetLogins")
	BrowserDeleteLogins = define[ProjectIDOptions, None]("browser.DeleteLogins")
)

var (
	// BrowserStateEvent is emitted whenever a session's browser starts, closes,
	// moves to a window or loads another page, so the one store the window
	// keeps of them stays true.
	BrowserStateEvent = defineEvent[BrowserState]("browser-state")

	// BrowserFrameEvents carries a base64 JPEG of a session's page while a pane
	// shows it, and a PNG once the page is still: per session, like terminal
	// output, so only that pane listens.
	BrowserFrameEvents = defineEventFamily[BrowserFrame]("browser:frame:")

	// BrowserAgentEvent is emitted each time the agent acts on its page, so the
	// pane can show that the page moved because of it, and where it clicked.
	BrowserAgentEvent = defineEvent[BrowserAgentAct]("browser-agent")

	// BrowserDownloadEvent is emitted when a file a session's page downloaded
	// is complete on disk, so the person learns where it went.
	BrowserDownloadEvent = defineEvent[BrowserDownload]("browser-download")

	// BrowserLoginsEvent is emitted when a project's BrowserLogins change.
	BrowserLoginsEvent = defineEvent[BrowserLogins]("browser-logins")
)

// BrowserLogins is whether project ID's pages keep their logins. Supported is
// false where the browser cannot keep any. Saved is whether a site left
// anything, signed in or only visited; it stays true after a deletion that
// failed, until one succeeds.
type BrowserLogins struct {
	ID        string `json:"id"`
	Supported bool   `json:"supported"`
	Keep      bool   `json:"keep"`
	Saved     bool   `json:"saved"`
}

// Download states, lich-browser's (browserwire), and DownloadFailed, lich's
// own for a download that ended without its file, which no engine sends.
const (
	DownloadInProgress = "inProgress"
	DownloadCompleted  = "completed"
	DownloadCanceled   = "canceled"
	DownloadFailed     = "failed"
)

// BrowserDownload is one file a session's page downloaded: Path is where it
// lands in the user's Downloads folder, under the name it keeps once
// complete; Bytes is what arrived so far.
type BrowserDownload struct {
	Owner string `json:"owner,omitempty"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	State string `json:"state"`
}

// BrowserState is a session's browser as the window shows it. Open false means
// it is gone; ByAgent says the agent started it rather than the window.
type BrowserState struct {
	Owner   string `json:"owner"`
	Open    bool   `json:"open"`
	Headed  bool   `json:"headed"`
	ByAgent bool   `json:"byAgent"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	// NewTab says URL is lich's own new-tab page, which the window shows as an
	// empty address under the title it names.
	NewTab bool `json:"newTab,omitempty"`
	// Dialog is the JavaScript dialog the page holds open until the person
	// or the agent answers it; nil when none is.
	Dialog *BrowserDialog `json:"dialog,omitempty"`
	// Tabs are the browser's tabs in the order the pane shows them.
	Tabs []BrowserTab `json:"tabs,omitempty"`
	// Idle is the reaper asking whether to close it: headless, no pane shows
	// it, and nobody used it for the idle window. It stays until browser.Close,
	// browser.Keep or a use answers it; the browser stays open meanwhile.
	Idle bool `json:"idle,omitempty"`
	// Reloads counts the loads of the page at the URL it was already at: a
	// reload, the agent's, the toolbar's or the page's own, or the agent
	// opening that URL again. The window's own page follows only a URL that
	// changed, so it loads again when this rises.
	Reloads int `json:"reloads,omitempty"`
	// KeepsLogins: what the page signs in to is there for its project's next
	// browser too (BrowserLogins).
	KeepsLogins bool `json:"keepsLogins,omitempty"`
}

// BrowserFrame is one screencast frame: Data is the base64 JPEG, Tab the
// BrowserTab.ID of the tab it is of. lich-browser sends no frames for a tab
// behind another, so the window keeps each tab's last one to show on a switch.
type BrowserFrame struct {
	Tab  string `json:"tab"`
	Data string `json:"data"`
}

// BrowserTab is one tab of a session's browser. ID is lich-browser's for it;
// Front marks the one shown and driven. In BrowserState, a DevTools tab
// follows the page tab it inspects, and is Front while the pane shows it in
// place of that page, which the agent still drives; Paused says that page is
// stopped in the debugger. The agent's list never holds a DevTools tab.
type BrowserTab struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
	// NewTab is BrowserState.NewTab for this tab.
	NewTab   bool `json:"newTab,omitempty"`
	Front    bool `json:"front,omitempty"`
	DevTools bool `json:"devtools,omitempty"`
	Paused   bool `json:"paused,omitempty"`
	// Loading is the tab's page loading, from its navigation's start until the
	// page and its resources finished or failed: whatever engine draws the
	// page sets it from its own main-frame load events.
	Loading bool `json:"loading,omitempty"`
	// Icon names the page's icon, a small PNG BrowserIcon returns, and
	// changes when the icon does; "" for a page whose icon is unknown or
	// does not load. browser-state carries the name, never the image.
	Icon string `json:"icon,omitempty"`
	// XID is the tab's native surface in lich-browser, which the window shows
	// over the pane (docs/lich-browser.md): an X window on Linux, an HWND on
	// Windows, a CAContext id on macOS; zero for a page the window shows by
	// screencast.
	XID uint64 `json:"xid,omitempty"`
}

// BrowserWindowOptions is the window's native window (an X window, an
// HWND or an NSWindow number), zero for none.
type BrowserWindowOptions struct {
	XID uint64 `json:"xid"`
}

// BrowserIconOptions names an icon by a BrowserTab's Icon.
type BrowserIconOptions struct {
	Key string `json:"key"`
}

// Tab actions: open a blank tab in front, bring Tab to the front, close Tab.
const (
	TabNew    = "new"
	TabSelect = "select"
	TabClose  = "close"
)

// BrowserTabOptions acts on session ID's tabs: Action is a Tab* constant,
// Tab the tab it acts on (none for TabNew), and URL where a new tab loads,
// blank when empty.
type BrowserTabOptions struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Tab    string `json:"tab,omitempty"`
	URL    string `json:"url,omitempty"`
}

// BrowserDialog is a JavaScript dialog a session's page opened. Type is
// alert, confirm, prompt or beforeunload. Default is a prompt's
// default text; URL is the page that opened it. Answer, on one the person
// answered, is DialogAccepted or DialogDismissed.
type BrowserDialog struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Default string `json:"default,omitempty"`
	URL     string `json:"url"`
	Answer  string `json:"answer,omitempty"`
}

// Dialog answers, as a page answer reports one the person gave.
const (
	DialogAccepted  = "accepted"
	DialogDismissed = "dismissed"
)

// BrowserDialogOptions answers session ID's open dialog: Accept is OK (Leave
// on a beforeunload), false is Cancel. Text is what a prompt returns on OK;
// nil keeps its default text.
type BrowserDialogOptions struct {
	ID     string  `json:"id"`
	Accept bool    `json:"accept"`
	Text   *string `json:"text,omitempty"`
}

// BrowserAgentAct is one agent action on its page. Action is click, type,
// press or scroll at a point; back, forward, reload or navigate, which the
// pane's toolbar does; accept or dismiss, the buttons of the pane's dialog
// card; tab-new, tab-select or tab-close, the header's tabs, with Tab the
// one it acted on; or "" for one that changes nothing on screen (reading
// the page, a screenshot). X and Y are where it acted, in CSS pixels, when it
// acted at a point; DY is a scroll's distance, positive down; URL is where a
// navigate went.
type BrowserAgentAct struct {
	Owner  string   `json:"owner"`
	Action string   `json:"action,omitempty"`
	X      *float64 `json:"x,omitempty"`
	Y      *float64 `json:"y,omitempty"`
	DY     int      `json:"dy,omitempty"`
	URL    string   `json:"url,omitempty"`
	// Tab is the tab a tab action acted on.
	Tab string `json:"tab,omitempty"`
}

// BrowserViewOptions sizes a session's page to the pane showing it: W and H in
// CSS pixels, Scale the device pixels per CSS pixel.
type BrowserViewOptions struct {
	ID    string  `json:"id"`
	W     int     `json:"w"`
	H     int     `json:"h"`
	Scale float64 `json:"scale"`
	// Drawn is the window drawing the page itself, in a web view of its own:
	// the backend lays its page out at W x H for the agent and sends no frames.
	Drawn bool `json:"drawn,omitempty"`
}

// BrowserDefaultViewOptions is the window's size: W and H in CSS pixels, Scale
// the device pixels per CSS pixel, which is Window, the window's own scale,
// times the page zoom.
type BrowserDefaultViewOptions struct {
	W      int     `json:"w"`
	H      int     `json:"h"`
	Scale  float64 `json:"scale"`
	Window float64 `json:"window"`
}

// BrowserMouseOptions is one pointer event over the pane, in CSS pixels.
// Type is press, release, move or wheel; Button is left, middle, right or
// none; DX and DY are a wheel's scroll in CSS pixels.
type BrowserMouseOptions struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Button    string  `json:"button,omitempty"`
	Clicks    int     `json:"clicks,omitempty"`
	DX        float64 `json:"dx,omitempty"`
	DY        float64 `json:"dy,omitempty"`
	Modifiers int     `json:"modifiers,omitempty"`
}

// BrowserKeyOptions is one key going down or up, for keys that do not type
// text (Enter, arrows, shortcuts): text goes through BrowserText. Key and Code
// are the DOM's KeyboardEvent.key and .code; Modifiers is CDP's bit set (Alt
// 1, Ctrl 2, Meta 4, Shift 8).
type BrowserKeyOptions struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Key       string `json:"key"`
	Code      string `json:"code,omitempty"`
	KeyCode   int    `json:"keyCode,omitempty"`
	Modifiers int    `json:"modifiers,omitempty"`
}

// BrowserNavOptions is the pane's toolbar: Action is back, forward, reload or
// go, and URL is where go loads.
type BrowserNavOptions struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	URL    string `json:"url,omitempty"`
}

// BrowserTextOptions types text into whatever has focus, the way an input
// method commits it.
type BrowserTextOptions struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// BrowserHandle is one session's browser: the id later calls take, and enough
// for a tool result to say which window it is. Downloads, on an open or a
// navigate, are what that load downloaded: a URL that answers with a file
// saves it and leaves the page where it was.
type BrowserHandle struct {
	ID        string            `json:"id"`
	URL       string            `json:"url"`
	Title     string            `json:"title"`
	Owner     string            `json:"owner"`
	Headed    bool              `json:"headed"`
	Downloads []BrowserDownload `json:"downloads,omitempty"`
}

// BrowserDrawOptions is a script that draws the window's layer over session
// ID's page (browserwire.LayerID).
type BrowserDrawOptions struct {
	ID     string `json:"id"`
	Script string `json:"script"`
}

// BrowserOpenOptions loads a URL in the session's browser, creating a headless
// one when the card has not opened a window yet.
type BrowserOpenOptions struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// BrowserInfoOptions reads session ID's page. WaitFor and WaitGone, when set,
// hold the read until that text is on the page's visible text, or off it
// (case-sensitive substring, the whole page, not only the viewport). Within,
// when set, is a CSS selector that limits the page text and the element list
// to the first element it matches.
type BrowserInfoOptions struct {
	ID       string `json:"id"`
	WaitFor  string `json:"waitFor,omitempty"`
	WaitGone string `json:"waitGone,omitempty"`
	Within   string `json:"within,omitempty"`
}

// BrowserTarget picks an element. Index is the one page-info stamped;
// selector is a CSS query; x/y are viewport coordinates. Coordinates win when
// set, then selector, then index.
type BrowserTarget struct {
	Index    *int     `json:"index,omitempty"`
	Selector string   `json:"selector,omitempty"`
	X        *float64 `json:"x,omitempty"`
	Y        *float64 `json:"y,omitempty"`
}

// BrowserClickOptions clicks in the session's browser.
type BrowserClickOptions struct {
	ID string `json:"id"`
	BrowserTarget
}

// BrowserTypeOptions types into the session's browser. An empty target types
// into whatever is focused.
type BrowserTypeOptions struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Clear bool   `json:"clear"`
	BrowserTarget
}

// BrowserPressOptions presses one named key. An empty target presses into
// whatever is focused.
type BrowserPressOptions struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	BrowserTarget
}

// BrowserScreenshotOptions captures the page to Path, or to a file lich
// chooses when Path is empty. Annotate draws each listed element's index on
// the image.
type BrowserScreenshotOptions struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Annotate bool   `json:"annotate"`
}

// BrowserScrollOptions scrolls the page by DY CSS pixels. Positive is down.
type BrowserScrollOptions struct {
	ID string `json:"id"`
	DY int    `json:"dy"`
}

type BrowserEvalOptions struct {
	ID     string `json:"id"`
	Script string `json:"script"`
}

// BrowserRect is an element's viewport box, integer pixels.
type BrowserRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// BrowserInteractive is one clickable or fillable node. It never carries a
// control's value: filled and checked say that typing landed.
type BrowserInteractive struct {
	Index   int         `json:"index"`
	Tag     string      `json:"tag"`
	Type    string      `json:"type,omitempty"`
	Role    string      `json:"role,omitempty"`
	Text    string      `json:"text"`
	Href    string      `json:"href,omitempty"`
	Rect    BrowserRect `json:"rect"`
	Filled  *bool       `json:"filled,omitempty"`
	Checked *bool       `json:"checked,omitempty"`
}

// BrowserPageInfo is what the agent reads instead of a screenshot.
type BrowserPageInfo struct {
	URL         string               `json:"url"`
	Title       string               `json:"title"`
	Text        string               `json:"text"`
	Interactive []BrowserInteractive `json:"interactive"`
	Truncated   bool                 `json:"truncated"`
	// InteractiveSame leaves Interactive out: it is the list the agent's last
	// page answer gave, every element and index as they were.
	InteractiveSame bool `json:"interactiveSame,omitempty"`
	// Downloads are the ones the agent has not heard of in their current
	// state: what its last action saved, or one it saw start and that ended
	// since.
	Downloads []BrowserDownload `json:"downloads,omitempty"`
	// WaitTimedOut says the text a read waited for never came (or never
	// went): the page is the one standing when the wait gave up.
	WaitTimedOut bool `json:"waitTimedOut,omitempty"`
	// ConsoleErrors are the errors the page's console showed since the
	// agent's last page answer, each one line cut short; ConsoleErrorsMore
	// counts those past the cap.
	ConsoleErrors     []string `json:"consoleErrors,omitempty"`
	ConsoleErrorsMore int      `json:"consoleErrorsMore,omitempty"`
	// Dialog is the JavaScript dialog the page holds open: until it is
	// answered (BrowserAnswerDialog) the page runs no script, so the rest of the
	// answer is the page as it stood when the dialog opened.
	Dialog *BrowserDialog `json:"dialog,omitempty"`
	// Dialogs are the ones the person answered in the pane since the agent's
	// last page answer.
	Dialogs []BrowserDialog `json:"dialogs,omitempty"`
}

// BrowserPointOptions is a point of session ID's page, in CSS pixels.
type BrowserPointOptions struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// BrowserElement is the element under a point, as a note on it names it.
// Label is its tag and text (button "Buy now"), empty when the point holds
// none; Selector finds it again, in the form browser.Click takes. Component
// and Source are the React component that drew it and where, when the page
// is a React development build. HTML is its markup, shortened, with no
// field's value. URL is the page's, without query or fragment.
type BrowserElement struct {
	Label     string      `json:"label"`
	Selector  string      `json:"selector"`
	Component string      `json:"component,omitempty"`
	Source    string      `json:"source,omitempty"`
	HTML      string      `json:"html"`
	URL       string      `json:"url"`
	Box       BrowserRect `json:"box"`
}

// BrowserLocateOptions asks where the elements Selectors find stand in
// session ID's page; one gone from the page, or hidden by what it scrolls
// in, answers an empty box. Reveal, when set, is a selector whose element
// the page first scrolls into view unless it already shows whole.
type BrowserLocateOptions struct {
	ID        string   `json:"id"`
	Selectors []string `json:"selectors"`
	Reveal    string   `json:"reveal,omitempty"`
}

// BrowserNewTabPageOptions is what the new-tab page is drawn with. Lang is the
// interface language's tag, which the page formats times in.
type BrowserNewTabPageOptions struct {
	Lang   string              `json:"lang"`
	Colors BrowserNewTabColors `json:"colors"`
	Text   BrowserNewTabText   `json:"text"`
}

// BrowserNewTabColors are the window's theme tokens as CSS hex colors, with
// an alpha pair when the token is translucent.
type BrowserNewTabColors struct {
	Background string `json:"background"`
	Card       string `json:"card"`
	Foreground string `json:"foreground"`
	Muted      string `json:"muted"`
	Border     string `json:"border"`
	Accent     string `json:"accent"`
	Pass       string `json:"pass"`
}

// BrowserNewTabText is every sentence of the new-tab page, in the interface
// language.
type BrowserNewTabText struct {
	Title        string `json:"title"`
	Address      string `json:"address"`
	AddressError string `json:"addressError"`
	Running      string `json:"running"`
	Worktree     string `json:"worktree"`
	Artifacts    string `json:"artifacts"`
	Recent       string `json:"recent"`
}

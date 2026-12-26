# Decision: the session browser is a lich-browser page beside the terminal

**Status: the card's Browser item opens it.** Right-click a session card →
**Browser**, above Open in. That puts the page beside the session's terminal,
wherever that terminal is shown. The agent drives the same page through
`lich browser` and the `browser_*` MCP tools.

## Where the page draws

lich's window is native (`docs/native-window.md`). On Linux it speaks Wayland
directly, without GTK, so no system webview fits inside it, and a page the
window held would die with it. The page lives in lich-browser
(`docs/lich-browser.md`, `internal/browser/webkit.go`): WebKitGTK on Linux,
WKWebView on macOS, WebView2 on Windows, started by the backend from beside
`lich` or from `LICH_BROWSER`. One page per session is the page the agent
drives and the person sees.

With X on Linux, and on Windows and macOS, the window places the front tab's
own surface over the pane (`native/internal/webview`); on X and Windows the
person's input reaches the page from the system, and on macOS the pane sends
it over the wire. On Wayland without X, lich-browser draws the
page off screen: `browser.Attach` starts its screencast at the pane's size;
each frame reaches the window as `browser:frame:<session>`, naming the tab it
is of. Once the page sends no frame for `stillAfter`, the backend sends one
PNG capture of what the pane shows, the front tab or its inspector, as the
next frame (`frameSink`), dropped if a JPEG came while it was taken or if it
is over `stillGrowth` times the JPEG it would replace; a frame byte for byte
the last one, which a capture draws, is no change, and any other frame within
`stillEcho` of a capture starts the settle over only `stillTries` times. The
pane's pointer, keys, committed text (an input method's or a paste) and
toolbar go back through `browser.Mouse`, `.Key`, `.Text` and `.Nav`.

A page opens at the scale the window draws pages at (`launchScale`, clamped to
1 to 1.5); a page zoom or a move to a monitor of another density reaches it as
its zoom (`Resize`), nothing reloaded. Neither the person's input nor the
toolbar lights anything up: only the agent's actions emit `browser-agent`,
which the pane shows as the agent chip and a mark where it clicked.

## Where there is no browser

lich-browser runs where it has a web engine and somewhere to draw. Where it
does not, there is no browser (`internal/browser/launcher_*.go`,
`lichbrowser.go`): Linux with neither `DISPLAY` nor `WAYLAND_DISPLAY` set, a
server reached over SSH among them; Windows without the WebView2 runtime; a
lich with no lich-browser beside it, or a `LICH_BROWSER` pointing nowhere; and
any other system. Every `browser_*` tool and `lich browser` then fail with an
error that starts `no browser:` and names the cause and what to do: run lich
in a graphical session, or build lich-browser from `native/`. The card's
Browser item opens an empty pane, and the window only logs the error. A lich-browser that does not start names its log file, which
on Windows says WebView2 is missing.

## Saved logins

A page keeps nothing past its close unless its project says so: Settings › Browser in a project's scope, off at
first, Linux only (`keepsStores`, `internal/browser/logins.go`). The pages its sessions open from then on share one
store, `<config>/lich/browser/<project id>`, mode 0700, and wear a key in the toolbar. A session in the sandbox
gets none (`store.LoginsProject`), and the sandbox hides that directory from it. The setting is the project's
`browser.keepLogins`; `api.BrowserLogins` is what the window reads, from `browser.Logins` and the `browser-logins`
event.

WebKit's own cookie file leaves out the cookies with no expiry date, the ones many sites sign a person in with, so
lich-browser writes those to `session-cookies` beside it, mode 0600 (`store_linux.c`). A store has no HTTP cache on
disk (`disk-cache-directory`): WebKit holds its records, page body and cookies included, for a second or more before
writing them, and clearing the store does not cancel them. What a site keeps with the Cache API is in the store's
`cache`, and is deleted with it.

Turning it off, or Delete, deletes the store (`emptyStore`). WebKit's call to clear a store answers true whatever
happened, so lich does not take its word: every page on the store goes blank on a context that keeps nothing
(`blank`), and one the backend lost track of closes. lich-browser then has WebKit clear the store, because WebKit's
network process writes what it holds on its own time, past the last page on it, and answers once it let go of the
store, its own last write of `session-cookies` included. lich takes
the store's `lock`, which says no lich-browser is on it, deletes the files, deletes again 2 seconds later what the
engine still wrote, and reads the directory; then the pages come back (`restore`). Until then what the agent asks
of them fails, to be tried again. A file left, a directory that cannot be read, a `lock` still held or a browser
that does not answer within 10 seconds is a failure: the pages come back on the store, the setting stays on and the
reason goes to the log, without the sites' names. A mark beside the store (`<project id>.deleting`) has it read as
saved until a deletion succeeds, a restart included.

## One browser per card

- the card's Browser item → its page beside its terminal, starting a
  browser on the new-tab page when there is none. A pane with no room for both
  refuses with a toast, as a split does.
- the agent's `browser_open` first → a browser, and a toast in the
  bottom-right corner whose Open shows that same page beside the terminal
- **Open in a window** → the same page moves to a window of its own
  (`PopOut`), as it is: nothing reloads, a half-filled form included; its pane
  goes. Browser on the card then brings that window forward, and closing the
  window ends the page.

`browser-state` tells the window when a browser starts, closes, moves to a
window or loads another page, and each tab's `loading`, from lich-browser's
own `tabs` events; `browser.Running` is what a window reads when it
attaches.

Each tab's `icon` names its page's icon, never the image: the window reads
the PNG once per name with `browser.Icon`. lich-browser hands each tab's icon
over as a PNG on its tab, and the backend keeps it by a hash of its bytes, for
every browser (`internal/browser/favicon.go`).

A browser no pane shows and no one used for five minutes is
never closed on its own: its state turns `idle`, the window asks with a toast,
and Close (`browser.Close`) or Keep open (`browser.Keep`, five more minutes)
answers. Unanswered, it stays open and is not asked about again; any use
withdraws the question. One a pane shows, or a window, is never asked about.

## The page belongs to its session, not to a tab

The page makes no tab in the strip and is a pane of no stored layout
(`native/cmd/lich-native/pages.go`). The window keeps, per session, whether
its page is on screen and how it sits against the terminal (side by side or
stacked, and the divider), under `lich.native.pages`, and the stage draws the
page beside that session's terminal: alone in its project, or inside whatever
layout holds the session. So the session is in one place with its page, the
page follows it in and out of every split, and closing a layout's tab hides
or closes no browser.

The pane's header is the page's tabs, always on show, with a new-tab button,
and carries the two ways out, which are the person's to pick:

- **Minimize** takes the page off the screen and leaves the browser running,
  for the agent to keep using. The card's Browser item brings it back on the
  page it was on. Taking the page's pane out with the unsplit key, or the
  terminal's out of that pair when the session is in no layout, does the same.
- **Close** (the ×) closes the browser.

For as long as the browser runs, the sidebar's tree shows it as a row under
its session, the globe in a ring and the page's host: a minimized browser is
seen there, its name muted. A click on the row shows the page, and its menu
holds Show or Minimize, Open in a window (the toolbar has no button for it) and Close
the browser.
A channel seat or a routine's own session has no card, so its browser's row sits under the member or bot it works
for, with the channel or the routine after the title.

An earlier build gave each page a locked layout tab holding only the session
and its page. The same session then showed in two tabs, that one and its
project's, and closing the tab left the browser running with nothing saying
so. A page pane such a build stored in a layout is dropped when the layouts
are read.

## What the agent may load

`http`, `https`, `about:blank`. Not `file:`, `javascript:`, `data:`, `chrome:`.
A local file inside the session's checkout, typed or sent as an absolute path
or a `file:` URL, loads over http instead (`internal/preview`): the backend
serves that checkout on `127.0.0.1`, at its `LICH_WORKTREE_PORT` plus 1000, so
each checkout is its own origin, and a path outside the checkout is refused.
A file in the session's artifact folder (`LICH_ARTIFACT_DIR`, `internal/artifact`),
where the agent writes the pages it makes to show the user, loads the same way
from a listener of its own at `LICH_WORKTREE_PORT` plus 2000, so those pages
never share the checkout's origin.
Page info never includes form values. Screenshots are files, their longest
side at most 1280 pixels (`shotMax`); a click at x and y is in that image's
pixels and lands scaled back to the page's. A session in the sandbox saves one
only in its checkout or its artifact folder. An annotated screenshot reads the
page first and draws each element's index on the image (`script.go`);
that read is not told, as its list never reached the agent in text. A click, key, tab or dialog
answer whose element list is the one the agent's last page answer gave says
so in one line instead (`internal/browser/told.go`); `browser_info` always
answers with the whole list of what it reads. With `within`, a CSS selector, it
reads the first element it matches (its text and the buttons and links under it,
not the element itself) and a selector that matches nothing is an error; the
actions that follow answer with the whole page. A same-origin iframe is read
where it stands, its text after the page's and its elements in page order with
their rects in the top viewport, and a selector steps into one with ` >>> `
(`iframe#app >>> button.save`), in `within` and in every target
(`pagescript.Frames`); a cross-origin iframe stays the frame element. Click, type and
press are real input events. A click, or the click a target of type or press
makes, by index or selector fails before dispatch when the element is disabled
or another one covers its click point, naming it (`covered by <div#consent-banner>`). `press` is named keys only. `browser_eval` runs
the agent's script in the front tab (`browser.Eval`) and answers with its
value, a string as it is and anything else as JSON, cut at 2000 characters; it
can read any field's value, so page info's rule ends where the agent asks.

A click, a key, a tab action or a dialog answer answers with the page once it
settled (`internal/browser/settle.go`): a navigation it started has its
document, the fetch and XHR requests that began since it did have landed, and
the document then went 100 ms without a change, all within 3 seconds, the
bounds chrome-devtools-mcp's own wait uses. A request from before the action,
a long poll, holds nothing, and neither does a change a timer makes later,
which `wait_for` is for. A reload, the agent's or the toolbar's, bypasses the
cache, and the checkout's and the artifact folder's listeners send their files
with `Cache-Control: no-cache`, so an edited stylesheet shows on the next load.

## Notes on the page

A bar floats over the bottom of the page with two tools, Select and Draw; the
one that is on stops the pointer reaching the page, and a click on it, or Esc,
turns it off. The bar's arrow folds it into a tab on the page's edge, which a
click unfolds; folded or not is kept for every page.

With Select on, the element under the pointer is outlined, the outline sliding
to the next element in 160 ms as the pointer moves, and a click opens a note on
it. With Draw on, use the outlined tool picker to switch from freehand to a
rectangle, ellipse or arrow. Drag from one corner to the opposite corner to
size a rectangle or ellipse, or from the tail to the tip to place an arrow.
The shape follows the pointer until release and uses the selected ink color.
The eraser after the colors
leaves a trail that fades behind the pointer; each stroke the trail touches, or
a click lands on, goes faint, whole (a stroke is one drag), and they go when
the button lets go. Ctrl+Z takes back the last stroke drawn or the last
erasing. The strokes stand on what the pane shows: the wheel does not scroll the
page while there are any, and a page navigated away from loses them.

What waits turns the bar into a tray, which never resizes the page, each noted
element pinned where it stands, and Send types it into the session's prompt as
one message: each element's label, page, a
selector `browser_click` takes, its React component when the page is a
development build, its markup without any field's value, and the note; then,
for a sketch, the path of a PNG, the frame the pane showed with the strokes on
it, its longest side at most 1280 pixels. The window draws that picture and
stores it among the session's dropped files (`internal/drop`), which a confined
session reads and which go when the session does. A note
opened from the tray or its pin scrolls its element into view first, unless it
already shows whole. An element inside a list, sidebar or dialog that scrolls
is outlined only where that box shows it, and one the box hides has no pin. The
page only answers what is where (`browser.ElementAt`, `browser.Locate`); the
outline, the pins, the strokes and the note are the window's, so nothing is
injected into the page.

On a page lich-browser shows in the window (X11), WebKit draws it at the
pane's scale, so the pointer and the boxes divide by one. The window's drawing
over the page (the bar or tray, the tag, the pins and the note) is cut out of
the page's X window, rounded corners and all, so it shows there; the outlines,
the sketch's strokes, the eraser and the agent's cursor are drawn by the page
itself (`browser.Draw`), in a layer of its own that takes no pointer, since a
cut would show the pane's background under them instead of the page. While Select or Draw is on the page lets the pointer
through to the window, and the wheel scrolls it from there unless strokes stand
on it. A sketch's picture there is a shot of the page as WebKit draws it, taken
with that layer hidden (`browser.Snapshot`), since the picture draws the
strokes itself.

## Console errors

Each page answer (`browser_info`, `browser_click`, `browser_press`) names the
errors the page's console showed since the agent's last one, once each, as
`console error:` lines: a `console.error` call, an uncaught exception with
where it was thrown, or an error the engine logs itself, such as a resource
that failed to load. Each is one line cut to 200 characters; past the first five, a
`(N more console errors)` line counts the rest. Warnings, info and log
messages are left out. The text is what the page logs, so a page that logs a
form's value hands it to the agent; lich reads nothing else.

## Dialogs

An `alert`, `confirm`, `prompt` or `beforeunload` the page opens stays open
until someone answers it, and until then the page runs no script and takes no
input. lich answers no dialog on its own:

- The pane shows it as a card over the top of the page, naming the site that
  opened it, with OK and Cancel (Leave and Stay for a `beforeunload`) and a
  field for a `prompt`. The person answers there.
- The agent's call that opened it answers at once, rather than hanging, with
  the page as it stood and a `dialog open:` line; any other call on that page
  fails with a message naming the dialog. `browser_dialog` (`lich browser
  dialog accept|dismiss`) answers it, and the pane plays the agent's cursor
  pressing the card's button. `text` is what a `prompt` returns on OK; left
  out, it returns its default text.
- Whichever answers first wins. A dialog the person answered reaches the
  agent's next page answer as a `dialog answered:` line.

## File inputs

A click on a file input opens the system's file chooser, the one the footer's
attach button opens, for one file or several as the input asks; what the
person picks fills the input, and Cancel leaves it as it was. It opens only
while a pane shows the page: an agent's click on a file input in a page nobody
is looking at leaves it empty, and no tool fills one.

## Languages of the page answer

The line tags of a page answer (`url:`, `title:`, `wait:`, `text:`,
`interactive`, `downloaded:`, `downloading:`, `console error:`, `dialog
open:`, `dialog answered:`) stay English: the tool descriptions name them. The
prose around them, the element list's legend, the filled and checked marks,
the note that more elements wait below, and what a held dialog asks of the
agent, follows the session's prompt language.

What the page wrote (`title:`, `console error:`, `dialog answered:` and
`dialog open:`, `text:`, the element list and its legend) sits between
`<page 3f9a1c2e>` and `</page 3f9a1c2e>`, a fresh random nonce per answer;
`url:`, `wait:`, the download lines and what a held dialog asks stay outside.
`browser_eval` and `lich browser eval` wrap their value the same way.

## Downloads

A file the page downloads lands in the user's Downloads folder
(`XDG_DOWNLOAD_DIR`, from the environment or `user-dirs.dirs`, on Linux;
`~/Downloads` elsewhere) under the name the page suggests, made unique the way
browsers do (`report (1).csv`): nothing already there is overwritten.
lich-browser writes it there directly. A click or key press that starts one
answers with a `downloaded:` line, its path and size, after waiting up to ten
seconds for it (`downloadWait`); one still running answers `downloading:`, and
the next page read says when it ends. `browser_open` and `browser_navigate` on
a URL that answers with a file download it the same way: the page stays where
it was, so the answer is the handle with `downloads` rather than an error.
`browser-download` tells the
window when a file is complete, and the window shows a toast naming it with a
button that opens its folder. The same holds in a window opened with Open in a
window.

## Tabs

The browser keeps a list of tabs and the pane shows one, the front tab. The pane's header shows the
pane's name and a + while there is one tab, and the tabs in its place once
there are more.

- What a tab opens in a new tab or window (`target=_blank`, `window.open`)
  joins the list right after it, in front when its opener was. Closing it,
  from the page's own `window.close()` or a ×, brings its opener back as it
  was, its script's state and login intact; a tab nobody opened gives way to
  the one beside it. `browser.TabNav` refuses to close the last page, so the
  window closes the browser instead when the person closes it.
- The + opens the new-tab page in front with the address field focused.
- The agent lists them with `browser_tabs` (`lich browser tabs`), by index,
  and opens, selects or closes one with `browser_tab` (`lich browser tab new
  [url] | select <i> | close <i>`), which answers with the page then in front.
  Every other tool acts on the front tab. The pane plays the agent's cursor
  pressing the tab, its × or the +.

## The new-tab page

A new tab, from the pane's +, and the first page of a browser the window
opened with no address (the card's Browser item, the pane attaching) load
lich's own page, `internal/newtab`, instead of `about:blank`. The agent's own
`browser_open` and `browser_tab new` with no URL keep `about:blank`: nobody
looks at a page the agent has not asked for.

- **Where it is served.** One listener of its own, on `127.0.0.1` from port
  27000 (`internal/preview`, `NewTabURL`), behind the same Host check as the
  checkout's and the artifact folder's, at `/new-tab/<session>`. It is not on
  the artifact origin: a page the agent wrote could then `fetch` the project's
  services and recent pages. A session lich does not know is a 404, and every
  response is `no-store` under a CSP that allows one nonce'd script. Like the
  other two listeners it has no token: the loopback bind and the Host check are
  all there is. Anything on the machine that knows a session's id can read its
  page, another session's agent included, and the page carries the project's
  services, the artifact names and the pages the browser visited.
- **What it lists**, each section gone when empty. Running in this project: the
  project's services that are running, by name and command (`api.Service` holds
  no URL or port, so a service row is not a link), and the checkout's
  `LICH_WORKTREE_PORT`, a link to `localhost:<port>` only while something
  listens on it. Artifacts of this session: the session's artifact folder, the
  list the Artifacts tab shows, newest first and cut at eight, each loaded from
  the artifact folder's listener; its age is formatted by the page's own script
  in the interface language. Recent: the last eight web pages the session's
  browser came to, newest first, each once, kept under the setting
  `browser.recent.<files key>` in the settings table (`store`) and dropped with
  the session's row (`SetSessionGone`), so they outlive a restart and a resume.
  `about:blank`, other schemes and the new-tab page are never kept.
- **The address field** is a form that GETs `/new-tab/<session>/go`, which
  answers a redirect to what `api.TypedURL` makes of the text, resolved by
  `browser.ResolveURL`: the rule of the toolbar's address, so a path inside the
  checkout loads from its listener and a blocked URL brings the page back with a
  line saying so. There is no web search.
- **Theme and words** are the window's: it sends them with `browser.NewTabPage`
  whenever its resolved theme (a followed system scheme, a theme's pair) or its
  interface language changes, and the page is drawn with the last it got, so a
  tab already open keeps its look until it is opened again. The CSS colors are
  checked as hex and the language as a tag before they reach the page. The page has
  no header over the address field: the project and a mark would tell the person
  what the sidebar already does. The font is Onest when it is installed and the system's otherwise; the window's copy is not reachable from
  the backend.
- **What the window does with it.** `BrowserState.NewTab` and `BrowserTab.NewTab`
  mark the page by its origin, never by a path another site could share. The
  address shows its placeholder instead of the URL, the tab and the sidebar row
  read as a blank tab, and the Select and Draw bar is off the page, as on DevTools.

## DevTools

The toolbar's DevTools button opens the engine's own inspector for the front
tab (`browser.DevTools`), WebKit's on Linux and macOS and Edge's DevTools on
Windows, as one more tab of the pane right after the tab it inspects, and
selects it (`docs/lich-browser.md`). With one open, the button is lit and only selects it. Back, forward, reload and the
address still act on the page, and closing the page tab closes its inspector.

- The agent never sees it. `browser_tabs` lists the pages only, with the page
  the inspector inspects in front, every tool keeps acting on that page, and a
  tab action naming a DevTools tab is refused (`agentTabs`, `Service.TabAct`).
- A page stopped in the inspector's debugger says so nowhere on the wire, so
  the agent's tools do not name the pause: a read answers with the document as
  it stood, and a click or a key waits on the paused page until the person
  resumes it or the call times out.

## Providers

Claude Code, Codex and opencode receive the tools at spawn. Antigravity,
oh-my-pi, Crush, Cursor CLI and Kiro receive them from the lich MCP server the
plugin registers. Downloads and dialogs reach all eight the same way: in the
answer of the same tools, and `browser_dialog` for all of them. Tabs too:
`browser_tabs` and `browser_tab` reach all eight. DevTools changes none of
the agent's tools, so it is the same on all eight.

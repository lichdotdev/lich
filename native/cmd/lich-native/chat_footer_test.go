package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

func TestAChatCarriesNoBalloonsAndNoBand(t *testing.T) {
	u := &window{settings: new(settingsScreen)}
	chat := sessionView{ID: "a", Kind: "claude",
		View: api.ViewChat}
	terminal := sessionView{ID: "t", Kind: "claude"}
	cases := []struct {
		name string
		v    stageView
		want int
		// a layout's panes keep their own band, so the stage's is none
		shown bool
	}{
		{"a chat", stageView{active: chat, hasActive: true}, 0, false},
		{"a layout whose focus is a chat", stageView{active: chat, hasActive: true, hasLayout: true, panes: map[string]sessionView{"a": chat, "t": terminal}}, 0, true},
		{"a layout of chats", stageView{active: chat, hasActive: true, hasLayout: true, panes: map[string]sessionView{"a": chat, "b": {ID: "b", Kind: "codex", View: api.ViewChat}}}, 0, false},
		{"a layout whose focus is a terminal", stageView{active: terminal, hasActive: true, hasLayout: true, panes: map[string]sessionView{"a": chat, "t": terminal}}, 0, true},
		{"the same agent as a terminal", stageView{active: terminal, hasActive: true}, 44, true},
	}
	for _, c := range cases {
		if got := u.ptyBand(pxGtx(), c.v); got != c.want {
			t.Errorf("%s: band %d, want %d", c.name, got, c.want)
		}
		if got := u.balloonsShown(c.v); got != c.shown {
			t.Errorf("%s: balloons shown %v, want %v", c.name, got, c.shown)
		}
	}
}

// y of a control's centre, for checking which line it stands on.
func centreY(t *testing.T, r *frameRig, label string) float32 {
	t.Helper()
	return r.at(t, label).Y
}

// boxFoot is where the composer's Send or Stop stands: the right end of the
// box's foot, in the chat rigs' window.
var boxFoot = image.Rect(1000, 720, 1100, 770)

func TestTheComposerHoldsOnlyTheProvidersControlsInItsBox(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.setOptions("s1", chatOptions())
	r.settle(t)
	plus := r.smallestClickIn(t, image.Rect(120, 720, 170, 770))
	model, mode := r.at(t, "Haiku 5.5 · Medium"), r.at(t, i18n.T("chat.choice.manual"))
	send := r.smallestClickIn(t, boxFoot)
	if !(plus.X < model.X && model.X < mode.X && mode.X < send.X) {
		t.Errorf("x of + %v, model %v, mode %v, Send %v: want them in that order", plus.X, model.X, mode.X, send.X)
	}
	for _, y := range []float32{model.Y, mode.Y, send.Y} {
		if y < plus.Y-8 || y > plus.Y+8 {
			t.Errorf("a control at y=%v, off the box foot's line (y=%v)", y, plus.Y)
		}
	}
	if ring := r.at(t, "42%"); ring.X <= mode.X || ring.X >= send.X || ring.Y < plus.Y-8 || ring.Y > plus.Y+8 {
		t.Errorf("the context ring at %v: want it on the box foot's line after the mode (x=%v) and before Send (x=%v)", ring, mode.X, send.X)
	}
	for _, label := range []string{"PR #7", "5h 28%", "10m", "opus 4.8"} {
		if r.shows(label) {
			t.Errorf("%q drawn in a chat: the footer's other items stay out of it", label)
		}
	}
	if r.shows(i18n.T("chat.composer.send")) {
		t.Error("Send carries its word: it is an icon with a tooltip")
	}
}

func TestSendAndStopAreIconsThatNameThemselvesInATooltip(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}})
	r.settle(t)
	hover := func(label string) {
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: r.smallestClickIn(t, boxFoot)})
		r.frame()
		r.now = r.now.Add(time.Second)
		r.frame()
		r.frames(3)
		if !r.shows(label) {
			t.Errorf("no tooltip %q over the button:\n%s", label, r.drawn())
		}
	}
	hover(i18n.T("chat.composer.send"))
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	hover(i18n.T("chat.composer.stop"))
	r.click(t, r.smallestClickIn(t, boxFoot))
	f.waitCall(t, api.ChatCancel.Name)
}

func TestTheComposerGrowsFromItsFloorToACeiling(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	height := func() int {
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; n.Desc.Gestures != 0 && b.Dx() == 960 && b.Min.Y > 200 {
				return b.Dy()
			}
		}
		t.Fatalf("no composer:\n%s", r.drawn())
		return 0
	}
	empty := height()
	if empty != 96 {
		t.Errorf("empty box %dpx tall, want 96", empty)
	}
	p := u.chats.pane("s1")
	p.editor.SetText(strings.Repeat("line\n", 3))
	r.settle(t)
	grown := height()
	p.editor.SetText(strings.Repeat("line\n", 80))
	r.settle(t)
	if capped := height(); !(empty < grown && grown < capped && capped <= 192) {
		t.Errorf("heights %d empty, %d at 4 lines, %d at 80: want growth to the 192 ceiling", empty, grown, capped)
	}
}

// The changes' line counts follow the branch they are on, with no file count
// (the user's call: the count of files said less than the lines).
func TestTheChangesFollowTheBranchUnderTheBox(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	branch, changes := r.at(t, "main"), r.at(t, "+0")
	if branch.X > changes.X || changes.X > float32(rigWindow.X/2) {
		t.Errorf("branch at x=%v, changes at x=%v: want the changes right after the branch", branch.X, changes.X)
	}
	if r.shows("2") {
		t.Errorf("the file count is drawn:\n%s", r.drawn())
	}
	if d := changes.Y - branch.Y; d < -20 || d > 20 || changes.Y < float32(boxFoot.Max.Y) {
		t.Errorf("branch at y=%v, changes at y=%v: want them on the line under the box", branch.Y, changes.Y)
	}
	r.click(t, changes)
	if !u.footer.git.open || u.footer.git.tab() != gitTabChanges {
		t.Error("the changes item did not open Changes")
	}
}

func TestTheBranchUnderTheComposerOpensTheGitPanel(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	if u.footer.git.open {
		t.Fatal("the Git panel starts open")
	}
	r.click(t, r.at(t, "main"))
	if !u.footer.git.open {
		t.Error("the branch did not open the Git panel")
	}
}

func TestTheProjectLeadsTheBranchUnderTheComposer(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.projects[0].Name = "lich"
	r.settle(t)
	if !r.shows("lich") || r.shows("/") {
		t.Fatalf("want the project before the branch, with no slash between:\n%s", r.drawn())
	}
	if project, branch := labelTop(t, r, "lich"), labelTop(t, r, "main"); project != branch {
		t.Errorf("project's top at y=%d, branch's at y=%d: want them on one line", project, branch)
	}
	if project, branch := labelLeft(t, r, "lich"), labelLeft(t, r, "main"); project >= branch {
		t.Errorf("project at x=%d, branch at x=%d: want the project first", project, branch)
	}
}

func chatOptions() []backend.ChatOption {
	return []backend.ChatOption{
		{ID: "model", Category: api.OptionModel, Current: "haiku", Choices: []backend.ChatChoice{{ID: "haiku", Label: "Haiku 5.5"}, {ID: "opus", Label: "Opus 5.5"}}},
		{ID: "effort", Category: api.OptionEffort, Current: "medium", Choices: []backend.ChatChoice{{ID: "low", Label: "Low"}, {ID: "medium", Label: "Medium"}}},
		{ID: "mode", Category: api.OptionMode, Current: "default", Choices: []backend.ChatChoice{
			{ID: "default"}, {ID: "plan", Label: "Plan mode"}, {ID: "bypassPermissions", Danger: true},
		}},
	}
}

func TestTheOptionsEventReplacesASessionsOptions(t *testing.T) {
	m := chatModel(api.ViewChat)
	m.chatEvent(t.Context(), chatEventOf(t, api.ChatOptionsEvent, api.ChatOptionsUpdate{SessionID: "s1", Options: chatOptions()}))
	if o, ok := m.chat.optionOf("s1", api.OptionEffort); !ok || o.Current != "medium" {
		t.Fatalf("effort = %+v, %v", o, ok)
	}
	m.chatEvent(t.Context(), chatEventOf(t, api.ChatOptionsEvent, api.ChatOptionsUpdate{SessionID: "s1", Options: chatOptions()[:1]}))
	if _, ok := m.chat.optionOf("s1", api.OptionEffort); ok {
		t.Error("an option the new list leaves out stayed")
	}
	if _, ok := m.chat.optionOf("s2", api.OptionModel); ok {
		t.Error("another session read the options")
	}
}

func TestAChoiceSentByIdAloneIsNamedForTheIdsLichKnows(t *testing.T) {
	for id, want := range map[string]string{
		"default": i18n.T("chat.choice.manual"), "manual": i18n.T("chat.choice.manual"),
		"plan": i18n.T("chat.choice.plan"), "auto": i18n.T("chat.choice.auto"),
		"bypassPermissions": i18n.T("chat.choice.yolo"), "yolo": i18n.T("chat.choice.yolo"),
		":read-only": i18n.T("chat.choice.readOnly"), ":workspace": i18n.T("chat.choice.workspace"),
		":danger-full-access": i18n.T("chat.choice.yolo"), "somethingNew": "somethingNew",
	} {
		if got := choiceLabel(backend.ChatChoice{ID: id}); got != want {
			t.Errorf("%s is %q, want %q", id, got, want)
		}
	}
	if got := choiceLabel(backend.ChatChoice{ID: "default", Label: "Ask first"}); got != "Ask first" {
		t.Errorf("the provider's label lost to ours: %q", got)
	}
}

func TestAnOptionWithNoChoiceOffersNoChip(t *testing.T) {
	m := chatModel(api.ViewChat)
	m.chat.setOptions("s1", []backend.ChatOption{{ID: "model", Category: api.OptionModel, Current: "x"}})
	if got := m.chat.optionSlots("s1"); len(got) != 0 {
		t.Errorf("slots %v for an option with nothing to choose", got)
	}
}

func TestAProviderOffersAChipOnlyForTheCategoriesItHas(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	cases := []struct {
		name    string
		options []backend.ChatOption
		shown   []string
		absent  []string
	}{
		{"model and effort share a chip", chatOptions()[:2], []string{"Haiku 5.5 · Medium"}, []string{i18n.T("chat.choice.manual")}},
		{"a model alone", chatOptions()[:1], []string{"Haiku 5.5"}, []string{"Haiku 5.5 · Medium", "Medium"}},
		{"an effort alone", chatOptions()[1:2], []string{"Medium"}, []string{"Haiku 5.5"}},
		{"a mode alone", chatOptions()[2:], []string{i18n.T("chat.choice.manual")}, []string{"Haiku 5.5", "Medium"}},
	}
	for _, c := range cases {
		u.model.chat.setOptions("s1", c.options)
		r.settle(t)
		for _, label := range c.shown {
			if !r.shows(label) {
				t.Errorf("%s: no chip %q:\n%s", c.name, label, r.drawn())
			}
		}
		for _, label := range c.absent {
			if r.shows(label) {
				t.Errorf("%s: drew %q", c.name, label)
			}
		}
	}
}

func TestADangerousModeShowsAsYoloAndIsMarkedInTheMenu(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	opts := chatOptions()
	opts[2].Current = "bypassPermissions"
	u.model.chat.setOptions("s1", opts)
	r.settle(t)
	if !r.shows(i18n.T("chat.choice.yolo")) {
		t.Fatalf("the active dangerous mode is not named:\n%s", r.drawn())
	}
	r.clickLabel(t, i18n.T("chat.choice.yolo"))
	if !r.shows("Plan mode") || !r.shows(i18n.T("chat.choice.manual")) {
		t.Errorf("the mode menu lost a choice:\n%s", r.drawn())
	}
	if !r.shows(i18n.T("chat.modeDetail.bypass")) {
		t.Errorf("the mode menu does not say what a mode does:\n%s", r.drawn())
	}
}

func TestTheOptionChipsTakeNoClickWhileTheAgentWorks(t *testing.T) {
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.chat.setOptions("s1", chatOptions())
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	r.click(t, r.at(t, "Haiku 5.5 · Medium"))
	if r.shows("Opus 5.5") {
		t.Error("the menu opened during a turn")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 0 {
		t.Errorf("called %v", f.calls)
	}
}

func TestAnotherPaneOfALayoutHasTheProvidersChipsAndNotTheFootersAttachOrRing(t *testing.T) {
	in := busySession()
	in.sessionID = "s2"
	u, r, _ := chatFramesIn(t, api.ViewChat, rigWindow, in)
	u.model.chat.setOptions("s1", chatOptions())
	r.settle(t)
	if !r.shows("Haiku 5.5 · Medium") || !r.shows(i18n.T("chat.choice.manual")) {
		t.Fatalf("the pane lost the provider's chips:\n%s", r.drawn())
	}
	for _, label := range []string{"42%", "5h 28%", "10m"} {
		if r.shows(label) {
			t.Errorf("%q drawn in a pane the footer does not follow", label)
		}
	}
}

// Each pane of a layout has the line under its box for its own session,
// whether the footer follows it or not.
func TestEachPaneOfALayoutShowsItsOwnBranchAndChanges(t *testing.T) {
	in := busySession()
	in.sessionID = "s2" // the footer follows the other pane
	u, r, _ := chatFramesIn(t, api.ViewChat, rigWindow, in)
	u.model.projects[0].Path = "/home/me/other"
	u.model.mu.Lock()
	u.model.git["/home/me/other"] = backend.DiffStats{Branch: "feature-x", Files: 3, Added: 5}
	u.model.mu.Unlock()
	r.settle(t)
	for _, label := range []string{"feature-x", "+5"} {
		if !r.shows(label) {
			t.Errorf("no %q under the pane's box, which is the session's own:\n%s", label, r.drawn())
		}
	}
	for _, label := range []string{"main", "+0"} {
		if r.shows(label) {
			t.Errorf("%q is the followed session's, drawn in another pane", label)
		}
	}
}

func labelLeft(t *testing.T, r *frameRig, label string) int {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			return n.Desc.Bounds.Min.X
		}
	}
	return -1
}

// pickEntry clicks the menu row whose text starts at label's glyph: a menu is
// one clickable, so the point at() finds for a row is the panel's centre.
func pickEntry(t *testing.T, r *frameRig, label string) {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			min := n.Desc.Bounds.Min
			r.click(t, f32.Pt(float32(min.X+4), float32(min.Y+8)))
			return
		}
	}
	t.Fatalf("no menu row %q:\n%s", label, r.drawn())
}

func TestTheChangesItemIsThereOnlyWhenThereAreChanges(t *testing.T) {
	in := busySession()
	in.git.Files = 0
	_, r, _ := chatFramesIn(t, api.ViewChat, rigWindow, in)
	r.settle(t)
	if !r.shows("main") {
		t.Fatalf("the branch is gone with the changes:\n%s", r.drawn())
	}
	for _, label := range []string{"0", "+0", "-0", i18n.T("shell.footerBar.reviewChanges")} {
		if r.shows(label) {
			t.Errorf("%q drawn for a checkout with no changes", label)
		}
	}
	_, r, _ = chatFramesIn(t, api.ViewChat, rigWindow, busySession())
	r.settle(t)
	if !r.shows("+0") {
		t.Errorf("no line counts for a checkout with changes:\n%s", r.drawn())
	}
}

// The item is quiet: nothing under it at rest, the kit's hover fill under the
// pointer, and never the lit fill the footer's button wears while Review is up.
func TestTheChangesItemHasNoFillAtRestAndNeverTheLitOne(t *testing.T) {
	u, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	rest := r.drawn()
	u.footer.w("changes").pressed = true
	u.footer.git.reveal()
	r.settle(t)
	if r.drawn() != rest {
		t.Error("the item changed with Review open: it must not be drawn pressed")
	}
	r.hover(r.at(t, "+0"))
	r.settle(t)
	if r.drawn() == rest {
		t.Error("the item has no hover fill")
	}
}

// The line under the box has chatCrumbsPad over it, between the box and the
// line, and under it, between the line and the bottom edge of the island, over
// the composer's own pad.
func TestTheLineUnderTheBoxHasSpace1AndAHalfOverIt(t *testing.T) {
	_, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	if chatCrumbsPad != 6 {
		t.Errorf("the room around the line is %v, want Space(1.5), 6dp", chatCrumbsPad)
	}
	top := labelTop(t, r, "main")
	boxBottom := -1
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; n.Desc.Gestures != 0 && b.Dx() == 960 && b.Min.Y > 200 {
			boxBottom = b.Max.Y
		}
	}
	if boxBottom < 0 {
		t.Fatalf("no composer box:\n%s", r.drawn())
	}
	const lineHeight = 16 // a TextXS line
	if got := top - boxBottom; got != int(chatCrumbsPad) {
		t.Errorf("the line starts %dpx under the box, want %v", got, chatCrumbsPad)
	}
	if got, want := rigWindow.Y-top, lineHeight+int(chatCrumbsPad)+int(chatComposerPad); got != want {
		t.Errorf("the line's top is %dpx from the bottom edge, want its %dpx height, %v under it and the composer's %v pad", got, lineHeight, chatCrumbsPad, chatComposerPad)
	}
}

// The hover fill of the changes item stands chatChangesPad round its text, and
// takes none of the line: the text keeps its place after the branch.
func TestTheChangesItemsFillGrowsOutwardFromItsText(t *testing.T) {
	_, r, _ := chatFrames(t, api.ViewChat)
	r.settle(t)
	if chatChangesPadX != 6 || chatChangesPadY != 4 {
		t.Errorf("padding %v by %v, want Space(1.5) by Space(1)", chatChangesPadX, chatChangesPadY)
	}
	var box, item image.Rectangle
	label := image.Pt(labelLeft(t, r, "+0"), labelTop(t, r, "+0")+4)
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		switch {
		case n.Desc.Gestures != 0 && b.Dx() == 960 && b.Min.Y > 200:
			box = b
		case n.Desc.Gestures != 0 && label.In(b) && b.Dy() < 60 && (item.Empty() || b.Dx() > item.Dx()):
			item = b
		}
	}
	if box.Empty() || item.Empty() {
		t.Fatalf("no box or item (%v, %v):\n%s", box, item, r.drawn())
	}
	if item.Dy() != 16+2*int(chatChangesPadY) {
		t.Errorf("the item is %dpx tall, want the line's 16 and %vpx round it", item.Dy(), chatChangesPadY)
	}
	if got := label.X - item.Min.X; got != int(chatChangesPadX) {
		t.Errorf("the text is %dpx in from the fill's left, want %v", got, chatChangesPadX)
	}
	if text := labelTop(t, r, "+0"); text-item.Min.Y != int(chatChangesPadY) {
		t.Errorf("the text is %dpx under the fill's top, want %v", text-item.Min.Y, chatChangesPadY)
	}
}

// A conflict shows where the line counts stand, a rebase's too, which leaves
// no merge to name on the branch.
func TestTheChangesItemShowsConflicts(t *testing.T) {
	in := busySession()
	in.git.Conflicted = []string{"a.go", "b.go"}
	u, r, _ := chatFramesIn(t, api.ViewChat, rigWindow, in)
	r.settle(t)
	if !r.shows("2") || r.shows("+0") {
		t.Fatalf("want the two conflicts where the line counts stand:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "2"))
	if !u.footer.git.open {
		t.Error("the conflict count did not open Changes")
	}
}

// A chat's chips are cut to the room, never left out as the footer's items
// are: the mode says what the agent may do without asking.
func TestANarrowChatKeepsItsModeChip(t *testing.T) {
	for _, mode := range []backend.ChatChoice{
		{ID: "bypassPermissions", Label: "Bypass permissions", Danger: true},
		{ID: "plan", Label: "Plan mode"},
	} {
		u, r, _ := chatFramesIn(t, api.ViewChat, image.Pt(377, 700), busySession())
		opts := chatOptions()
		opts[2].Current, opts[2].Choices = mode.ID, []backend.ChatChoice{mode}
		u.model.chat.setOptions("s1", opts)
		r.settle(t)
		if !r.shows(mode.Label) {
			t.Errorf("%s is gone from a 377 wide chat:\n%s", mode.Label, r.drawn())
		}
	}
}

// The line under another pane's composer is inert: no click target, no hand
// cursor, no tooltip and no hover fill.
func TestAnUnfocusedPanesComposerLineIsInert(t *testing.T) {
	u, r := stageFrames(t, dockArtifacts)
	in := busySession()
	in.sessionID = "b"
	checkout := footerSlot{ID: "checkout", Text: "feat/b", Hint: "Where b works"}
	changes := footerSlot{ID: "changes"}
	u.footer.shown.sessionID = "a"
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.chatCrumbs(gtx, th, sessionView{ID: "b"}, in, chatFooter{checkout: &checkout, changes: &changes}, ui.TextXS)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	line := r.glyph(t, "feat/b")
	for _, n := range r.nodes() {
		// the root's own area fills the window
		if b := n.Desc.Bounds; n.Desc.Gestures&input.ClickGesture != 0 && !b.Empty() && b.Dy() < int(ui.RowHeight) {
			t.Errorf("a click target at %v", b)
		}
	}
	rest := r.drawn()
	for x := 4; x < rigWindow.X/2; x += 8 {
		r.hover(f32.Pt(float32(x), float32(line.Y)))
		if r.router.Cursor() == pointer.CursorPointer {
			t.Fatalf("a hand cursor at x=%d", x)
		}
		r.now = r.now.Add(2 * time.Second)
		r.settle(t)
		if got := r.drawn(); got != rest {
			t.Fatalf("hovering x=%d drew something more:\n%s", x, got)
		}
	}
}

// A mode's line says what the mode does on that provider: ours where lich
// knows it, the provider's own where it does not, and none where neither does.
func TestAModesLineIsWhatItDoesOnThatProvider(t *testing.T) {
	own := backend.ChatChoice{ID: "default", Description: "The provider's words"}
	for _, c := range []struct {
		kind, id, want string
	}{
		{claudeKind, "default", i18n.T("chat.modeDetail.askActions")},
		{claudeKind, "bypassPermissions", i18n.T("chat.modeDetail.bypass")},
		{codexKind, ":danger-full-access", i18n.T("chat.modeDetail.fullAccess")},
		{"antigravity", "default", i18n.T("chat.modeDetail.askActions")},
		{"omp", "default", i18n.T("chat.modeDetail.never")},
		{opencodeKind, "plan", i18n.T("chat.modeDetail.planNoEdit")},
		{opencodeKind, "default", "The provider's words"},
		{"cursor", "default", "The provider's words"},
		{"kiro", "default", "The provider's words"},
		{"crush", "default", "The provider's words"},
	} {
		choice := own
		choice.ID = c.id
		if got := modeDetail(c.kind, choice); got != c.want {
			t.Errorf("%s %s reads %q, want %q", c.kind, c.id, got, c.want)
		}
	}
	if got := modeDetail("crush", backend.ChatChoice{ID: "yolo"}); got != "" {
		t.Errorf("a mode nobody describes reads %q", got)
	}
}

// A mode's glyph goes by the provider and the mode's id, never by the words it
// is named in, the shield for a mode lich does not know.
func TestAModesIconGoesByItsID(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, locale := range []i18n.Locale{i18n.EN, i18n.PtBR} {
		i18n.SetCurrent(locale)
		for _, c := range []struct {
			kind, id string
			want     *icons.Icon
		}{
			{claudeKind, "default", icManual},
			{claudeKind, "acceptEdits", icEdits},
			{claudeKind, "plan", icPlan},
			{claudeKind, "auto", icMode},
			{claudeKind, "dontAsk", icDenied},
			{codexKind, ":read-only", icMode},
			{codexKind, ":workspace", icMode},
			{"antigravity", "default", icManual},
			{"antigravity", "accept-edits", icEdits},
			{"antigravity", "plan", icPlan},
			{opencodeKind, "build", icMode},
			{opencodeKind, "plan", icPlan},
			{"omp", "default", icMode},
			{"omp", "plan", icPlan},
			{"crush", "default", icMode},
			{cursorKind, "agent", icMode},
			{cursorKind, "plan", icPlan},
			{cursorKind, "ask", icManual},
			{kiroKind, "kiro_default", icMode},
			{kiroKind, "kiro_planner", icPlan},
			{kiroKind, "my-agent", icMode},
		} {
			// a provider's own name for it, as Claude Code's "Plan mode"
			choice := backend.ChatChoice{ID: c.id, Label: "Plan mode"}
			if got := modeIcon(c.kind, choice); got != c.want {
				t.Errorf("%s %s %s: the wrong glyph", locale, c.kind, c.id)
			}
		}
	}
}

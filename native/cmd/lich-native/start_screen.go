package main

import (
	"image"
	"math"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// startBackdropID is the stage's backdrop while it holds no session.
const startBackdropID = "stage"

// startPart is one of the two things the start screen stands on the canvas,
// recorded to be placed.
type startPart struct {
	call op.CallOp
	size image.Point
}

func recordStart(gtx C, w layout.Widget) startPart {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return startPart{m.Stop(), d.Size}
}

// standStart places hero over body where a new conversation has its question
// over its composer, so the first message moves nothing sideways, and reports
// the body's top. A pane too low for both draws the body alone at its foot.
func (u *window) standStart(gtx C, hero, body layout.Widget) (top, height int) {
	w, h := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	hd, bd := recordStart(gtx, hero), recordStart(gtx, body)
	room := h - hd.size.Y - bd.size.Y
	below := room - int(float32(room)*chatStartRise)
	fade := float32(1)
	if room <= 0 {
		below, fade = 0, 0
	}
	top = h - bd.size.Y - below
	at := image.Pt((w-hd.size.X)/2, top-hd.size.Y)
	s := &u.start.mark
	s.stand(gtx, at, hd.size, bd.size, w, u.chatWidth)
	s.markFade, s.block = fade, image.Rectangle{}
	if fade > 0 {
		off := op.Offset(at).Push(gtx.Ops)
		hd.call.Add(gtx.Ops)
		off.Pop()
	}
	off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	bd.call.Add(gtx.Ops)
	off.Pop()
	return top, bd.size.Y
}

// startView is the stage of a project with no session on it.
func (u *window) startView(gtx C, th *ui.Theme) D {
	size := gtx.Constraints.Max
	p, ok := u.model.project()
	if !ok {
		return D{Size: size}
	}
	d := u.start.draft(p.ID)
	d.sessions, d.drawn = len(p.Sessions), true
	server := backend.ServerOf(p.ID)
	switch {
	case u.model.agentlessServer() != "" || server == "" && u.model.providersOn(server).noneInstalled():
		u.startNoAgent(gtx, th, p, server)
	default:
		u.startAgent(gtx, th, p, d)
	}
	return D{Size: size}
}

// startNoAgent is the start screen of a machine with no agent: the way to one,
// and on this computer a terminal meanwhile.
func (u *window) startNoAgent(gtx C, th *ui.Theme, p backend.Project, server string) {
	if u.start.setUp.Clicked(gtx) {
		u.reopenWelcome()
	}
	if u.start.install.Clicked(gtx) {
		u.showServerProviders(server)
	}
	if u.start.shell.Clicked(gtx) {
		go u.newSession(launchRequest{kind: "shell"}, "")
	}
	title := i18n.T("shell.emptySessions.noAgentTitle")
	description := i18n.T("shell.emptySessions.noAgentHint")
	name := ""
	if server != "" {
		name = u.settings.serverName(server)
		title = i18n.T("shell.emptySessions.noAgentOnTitle", i18n.Args{"server": name})
		description = i18n.T("shell.emptySessions.noAgentOn", i18n.Args{"server": name})
	}
	buttons := func(gtx C) D {
		if server != "" {
			b := th.Button(&u.start.install, i18n.T("shell.emptySessions.installAgentOn", i18n.Args{"server": name}))
			b.Variant = ui.VariantSecondary
			return u.spot(gtx, tourNewEmpty, b.Layout)
		}
		set := th.Button(&u.start.setUp, i18n.T("shell.emptySessions.setUp"))
		set.Variant = ui.VariantSecondary
		term := th.Button(&u.start.shell, i18n.T("shell.emptySessions.newTerminal"))
		term.Variant, term.Icon = ui.VariantGhost, icSquareTerminal
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(set.Layout), ui.Gap(2),
			layout.Rigid(cleared(th, func(gtx C) D { return u.spot(gtx, tourNewEmpty, term.Layout) })))
	}
	hero := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(chatStartSlot),
			layout.Rigid(layout.Spacer{Height: chatStartGap}.Layout),
			layout.Rigid(clearedPadded(th, th.Text(chatStartQuestionSize, title).Weight(font.SemiBold).Centered().Layout)),
			layout.Rigid(layout.Spacer{Height: ui.Space(2)}.Layout),
			layout.Rigid(clearedPadded(th, th.Text(ui.TextXS, description).Muted().Centered().Layout)),
			layout.Rigid(layout.Spacer{Height: ui.Space(4)}.Layout),
			layout.Rigid(buttons),
			layout.Rigid(layout.Spacer{Height: ui.Space(4)}.Layout),
		)
	}
	u.standStart(gtx, hero, func(gtx C) D {
		return layout.Center.Layout(centredRow(gtx), func(gtx C) D { return cleared(th, u.startCrumbs(th, p))(gtx) })
	})
}

// centredRow is gtx as wide as its room and as tall as what is in it.
func centredRow(gtx C) C {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	gtx.Constraints.Max.Y = math.MaxInt32
	return gtx
}

// startCrumbs is the line naming where the session would open: the server,
// the project and its branch.
func (u *window) startCrumbs(th *ui.Theme, p backend.Project) layout.Widget {
	bright := *th
	bright.Palette.MutedForeground = th.Foreground
	return func(gtx C) D {
		var row []layout.FlexChild
		add := func(w layout.Widget) {
			if len(row) > 0 {
				row = append(row, ui.Gap(chatCrumbGap))
			}
			row = append(row, layout.Rigid(w))
		}
		if server := backend.ServerOf(p.ID); server != "" {
			name := u.settings.serverName(server)
			add(func(gtx C) D { return crumbText(gtx, &bright, icServer, name, chatStartCrumbSize) })
		}
		add(func(gtx C) D { return crumbText(gtx, &bright, icFolder, p.Name, chatStartCrumbSize) })
		if git, ok := u.model.gitStatus(p.Path); ok && git.Branch != "" {
			add(func(gtx C) D { return u.startBranch(gtx, &bright, git.Branch) })
		}
		return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
}

// startBranch is the branch of the start line, the click into Changes there.
// It shares the footer's branch clickable, which actGit reads before the stage
// is laid out. The hover fill grows outward, so the line keeps its place.
func (u *window) startBranch(gtx C, th *ui.Theme, branch string) D {
	w := u.footer.w("checkout")
	m := op.Record(gtx.Ops)
	d := crumbText(gtx, th, icBranch, branch, chatStartCrumbSize)
	text := m.Stop()
	pad := image.Pt(gtx.Dp(chatChangesPadX), gtx.Dp(chatChangesPadY))
	return u.footer.tour.Anchor(gtx, worktreesBranch, func(gtx C) D {
		defer op.Offset(image.Pt(-pad.X, -pad.Y)).Push(gtx.Ops).Pop()
		tip := th.Tooltip(u.footer.root, &w.tip, i18n.T("shell.footerBar.reviewChanges"))
		tip.Layout(gtx, func(gtx C) D {
			return w.click.Layout(gtx, func(gtx C) D {
				size := d.Size.Add(pad.Mul(2))
				if w.click.Hovered() {
					fill := gtx
					fill.Constraints = layout.Exact(size)
					ui.Fill(fill, th.Over(ui.Alpha(th.Accent, ui.GhostHoverFill)), ui.RadiusLG)
				}
				defer op.Offset(pad).Push(gtx.Ops).Pop()
				text.Add(gtx.Ops)
				return D{Size: size}
			})
		})
		return d
	})
}

// startShows is what a start screen draws for the agent it would run.
type startShows struct {
	kind  string
	facts startFacts
	// read is whether facts answered, without which nothing under the question
	// is drawn: a box must not flash where Settings asks for the terminal.
	read bool
	// chat is whether the agent has a chat, box whether the composer is drawn.
	chat, box bool
}

func (u *window) startState(d *startDraft, p backend.Project) startShows {
	v := startShows{kind: u.launchKind(d, p.ID)}
	u.readStartFacts(d, p.ID, v.kind)
	v.facts, v.read = d.read(v.kind)
	v.chat = u.model.chat.offers(startKey(p.ID), v.kind)
	v.box = v.read && v.chat && v.facts.view == api.ViewChat
	return v
}

// startAgent is the start screen of a machine with an agent: the question over
// the composer, or over the button where the session has no chat to write to,
// and the closed conversations under it.
func (u *window) startAgent(gtx C, th *ui.Theme, p backend.Project, d *startDraft) {
	from := u.chats.pane(startKey(p.ID))
	u.takeStart(d, from)
	v := u.startState(d, p)
	pane := from
	if born := d.birth(); born != "" {
		pane = u.chats.pane(born)
	}
	if u.start.open.Clicked(gtx) {
		go u.newSession(launchRequest{kind: v.kind}, "")
	}
	if v.box {
		u.startActs(gtx, p, d, pane, v.kind)
	}
	hero := func(gtx C) D { return chatStartHero(gtx, th, startKey(p.ID), p.Name) }
	body := func(gtx C) D {
		switch {
		case !v.read:
			return D{Size: image.Pt(gtx.Constraints.Max.X, 0)}
		case v.box:
			return chatColumn(gtx, u.chatWidth, chatComposerGap, chatComposerPad, 0, func(gtx C) D {
				return u.startComposer(gtx, th, p, d, pane, v)
			})
		}
		return layout.Center.Layout(centredRow(gtx), func(gtx C) D { return u.startButtons(gtx, th, p, d, pane, v) })
	}
	if pane.start.top > 0 {
		pane.slashRoom = pane.start.top + pane.start.composerH
	}
	top, height := u.standStart(gtx, hero, body)
	pane.start.top, pane.start.composerH = top, height
	under := top + height
	if v.box {
		under -= gtx.Dp(chatComposerPad) // the column's foot, under the line
	}
	u.startRecent(gtx, th, p, d, pane, v, under)
}

// startButtons is New session where the session is drawn as its terminal,
// beside the agent picker for one that has no chat at all.
func (u *window) startButtons(gtx C, th *ui.Theme, p backend.Project, d *startDraft, pane *chatPane, v startShows) D {
	b := th.Button(&u.start.open, i18n.T("shell.emptySessions.newSession"))
	b.Icon, b.Variant = icPlus, ui.VariantSecondary
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(layout.Spacer{Height: ui.Space(3)}.Layout),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return u.spot(gtx, tourNewEmpty, b.Layout) }),
				layout.Rigid(func(gtx C) D {
					if v.chat {
						return D{}
					}
					return layout.Inset{Left: ui.Space(2)}.Layout(gtx, cleared(th, func(gtx C) D {
						return u.startAgentChip(gtx, th, p, d, pane, v.kind)
					}))
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: ui.Space(3)}.Layout),
		layout.Rigid(func(gtx C) D { return cleared(th, u.startCrumbs(th, p))(gtx) }),
	)
}

// startActs runs the composer's keys and clicks before it is drawn. pane is
// the start's own box, or the session's being born.
func (u *window) startActs(gtx C, p backend.Project, d *startDraft, pane *chatPane, kind string) {
	at := startKey(p.ID)
	if files, landing := u.chats.takeAttached(at); len(files) > 0 || landing {
		pane.attached = addFiles(pane.attached, files)
	}
	pane.dragging = u.drop.hinting(at) || *flagDropHint
	u.drop.add(at, image.Rectangle{Min: u.islandAt, Max: u.islandAt.Add(gtx.Constraints.Max)})
	pane.cardActs(gtx)
	if pane.attachPick.Clicked(gtx) {
		go u.startAttach(at)
	}
	sv := sessionView{ID: at, Kind: kind, path: p.Path, projectID: p.ID}
	pane.paths = u.chatPaths(pane, sv, 0)
	pane.mention.act(gtx, &pane.editor, u.theme.Overlays)
	pane.refPick.act(gtx, &pane.editor, u.theme.Overlays)
	keys := u.terminalTakesKeys(gtx) && !pane.picker.panel.Opened() && !u.start.agent.Opened()
	if keys && !gtx.Focused(&pane.editor) && !pane.recent.focused(gtx) {
		gtx.Execute(key.FocusCmd{Tag: &pane.editor})
	}
	if pane.recent.visible {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &pane.editor, Name: key.NameTab})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				gtx.Execute(key.FocusCmd{Tag: &pane.recent.clicks[0].Clickable})
			}
		}
	}
	u.pasteKeys(gtx, pane, at)
	pane.undo.Handle(gtx, &pane.editor)
	send := pane.send.Clicked(gtx)
	for {
		ev, ok := pane.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			send = true
		}
	}
	if send {
		u.sendStart(p, d, pane, kind)
	}
}

// startAttach picks a file on this computer: nothing exists to copy it to
// until Send.
func (u *window) startAttach(id string) {
	path, err := u.client.PickFile(u.ctx, i18n.T("footer.attach.pickTitle"))
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
		return
	}
	if path != "" {
		u.chats.attachIn(id, []backend.Attachment{{Path: path}})
		u.model.invalidate()
	}
}

// startComposer is the chat's composer over a session not born yet, and the
// line naming where it opens.
func (u *window) startComposer(gtx C, th *ui.Theme, p backend.Project, d *startDraft, pane *chatPane, v startShows) D {
	fill := composerFill(th, false)
	on := th.On(fill)
	name := u.model.providersOn(backend.ServerOf(p.ID)).snapshot().nameOf(v.kind)
	ta := composerField(on, pane, i18n.T("chat.composer.placeholder", i18n.Args{"provider": name}))
	ta.Size, ta.Leading = markdown.BodySize, markdown.BodySize*markdown.LineHeightScale
	head := recordStart(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return u.startNote(gtx, on, d, name) }),
			layout.Rigid(func(gtx C) D { return u.composerStrip(gtx, th, pane) }),
		)
	})
	ta.MaxHeight += gtx.Metric.PxToDp(head.size.Y)
	ta.Head = func(gtx C) D {
		head.call.Add(gtx.Ops)
		return D{Size: head.size}
	}
	ta.Foot = u.startChips(on, p, d, pane, v)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			box := u.spot(gtx, tourNewEmpty, func(gtx C) D { return drawComposerBox(gtx, th, pane, ta, false) })
			u.startLists(gtx, th, p, pane, box)
			return box
		}),
		layout.Rigid(func(gtx C) D { return cleared(th, u.startCrumbs(th, p))(gtx) }),
	)
}

// startLists are the lists that open over the box and need no agent running:
// the files and refs of the checkout.
func (u *window) startLists(gtx C, th *ui.Theme, p backend.Project, pane *chatPane, box D) {
	gtx.Constraints.Max.X = box.Size.X
	corner := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &pane.boxTop)
	corner.Pop()
	room := pane.slashRoom - box.Size.Y - gtx.Dp(2*chatComposerGap)
	files, _, _ := pane.files.get()
	pane.mention.refresh(gtx, &pane.editor, files, nil, u.theme.Overlays)
	pane.mention.layout(gtx, th, room)
	pane.refPick.refresh(gtx, &pane.editor, func() []api.Ref { refs, _ := u.model.refs.latest(p.Path); return refs }, u.theme.Overlays)
	pane.refPick.layout(gtx, th, room)
}

// startNote is the line over the box's text: the session being opened, or why
// the last one was refused.
func (u *window) startNote(gtx C, on *ui.Theme, d *startDraft, agent string) D {
	d.mu.Lock()
	born, reason := d.born, d.reason
	d.mu.Unlock()
	var line ui.LabelStyle
	switch {
	case born != "":
		line = on.Text(ui.TextXS, i18n.T("chat.start.starting", i18n.Args{"provider": agent})).Muted()
	case reason != "":
		line = on.Text(ui.TextXS, i18n.T("chat.start.failed", i18n.Args{"reason": reason})).In(on.Destructive).Wrapped()
	default:
		return D{}
	}
	return layout.Inset{Top: chatComposerPadY, Left: chatComposerPadX, Right: chatComposerPadX}.Layout(gtx, line.Layout)
}

// startRecent draws the closed conversations of the folder and agent under the
// block, while nothing is typed; a click opens that one's card again.
func (u *window) startRecent(gtx C, th *ui.Theme, p backend.Project, d *startDraft, pane *chatPane, v startShows, at int) {
	pane.recent.visible = false
	list := v.facts.recent
	if !v.read || len(list) == 0 || !pane.boxEmpty() {
		return
	}
	list = list[:min(len(list), chatRecentShown)]
	for i, r := range list {
		if pane.recent.clicks[i].Clicked(gtx) && d.claimResume() {
			closed := backend.ClosedSession{ID: r.SessionID, ProjectID: p.ID, ProjectName: p.Name, ProjectPath: p.Path, Label: r.Label}
			go func() {
				if !u.resumeParked(closed) {
					d.releaseResume()
				}
			}()
		}
	}
	u.start.mark.block = u.placeRecent(gtx, th, pane, list, at)
}

// claimResume is whether no reopen of d's list is under way or done since it
// was read: a second click must not open a second card.
func (d *startDraft) claimResume() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	taken := d.resuming
	d.resuming = true
	return !taken
}

// releaseResume lets the list be clicked again after a reopen that failed.
func (d *startDraft) releaseResume() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resuming = false
}

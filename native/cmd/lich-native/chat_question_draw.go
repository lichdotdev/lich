package main

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// chatPreviewShare is how much of the card the option list takes beside a
// preview, the mockup's 1fr 1fr.
const chatPreviewShare = 0.5

// chatAnswerJoin joins the options picked for one ask in the answered card.
const chatAnswerJoin = ", "

// chatRecommended ends the label of the option the agent recommends: Claude
// Code's AskUserQuestion prompt tells the model to add it.
const chatRecommended = "(Recommended)"

// The "Other…" field is laid out over its row's line: chatOtherPadX is
// ui.Input's own inner padding, pulled back so its text starts where the
// labels do, and chatOtherHeight its height, chatOtherPadY of it above and
// under the line.
var (
	chatOtherPadX   = ui.Space(2.5)
	chatOtherPadY   = ui.Space(1)
	chatOtherHeight = ui.Space(7)
)

// chatLeadLine is a line of TextXS, its leading (text-xs/4).
const chatLeadLine unit.Sp = 16

var icQuestionDecline = icons.Lucide("x")

// chatAsking is the waiting question's card, over the composer, a gap under
// it; nothing while none waits.
func (u *window) chatAsking(gtx C, th *ui.Theme, p *chatPane, sv sessionView) D {
	waiting := questionWaiting(u.model.chat.of(sv.ID))
	if waiting == nil {
		return D{}
	}
	it := *waiting
	if it.Question.Proposal != nil {
		it = proposalShown(it)
	}
	q := p.quiz(it.ID, it.Question.Questions)
	q.proposal = it.Question.Proposal != nil
	// it grows out of the box's left corner, as the lists over it do
	q.motion.track(gtx.Now, true, "")
	m := op.Record(gtx.Ops)
	d := layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return chatQuestionCard(gtx, th, q, it.Question.Questions, chatAskHead{mark: chatAskDot})
	})
	call := m.Stop()
	defer q.motion.push(gtx, d.Size, 0)()
	call.Add(gtx.Ops)
	return d
}

// asksInComposer is whether it is a question the composer holds while it
// waits, instead of the conversation: all but a plan, which stays in it.
func asksInComposer(it backend.ChatItem) bool {
	return it.Kind == api.ItemQuestion && it.Question != nil && it.Question.Reply == nil && it.Question.Proposal == nil
}

// chatQuestion is a question in the conversation: once answered, the answer
// as the person's own message; nothing while it waits over the composer.
func chatQuestion(gtx C, th *ui.Theme, it backend.ChatItem) D {
	if it.Question.Reply == nil {
		return D{}
	}
	if it.Question.Proposal != nil {
		it = proposalShown(it)
	}
	return chatQuestionAnswered(gtx, th, it.Question.Questions, it.Question.Reply)
}

// chatQuestionCard is the box of a question waiting, its card q: the question
// is its title, under the tabs when there are several.
func chatQuestionCard(gtx C, th *ui.Theme, q *chatQuiz, asks []api.ChatAsk, head chatAskHead) D {
	box := th.On(th.Raised())
	return layout.Background{}.Layout(gtx,
		chatAskBox(box),
		func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(3), Left: chatPermitPad, Right: chatPermitPad}.Layout(gtx, func(gtx C) D {
				// Flexed, so a plan takes only what the question and its
				// answers leave.
				plan := layout.Rigid(func(C) D { return D{} })
				if head.plan != nil {
					plan = layout.Flexed(1, func(gtx C) D { return head.plan(gtx, box) })
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					head.top(box),
					layout.Rigid(func(gtx C) D { return chatQuestionHead(gtx, box, q, asks, head.mark) }),
					plan,
					layout.Rigid(func(gtx C) D { return chatAskText(gtx, box, q, asks) }),
					layout.Rigid(func(gtx C) D { return chatQuestionBody(gtx, box, q, asks) }),
				)
			})
		})
}

// chatLeadLines is how many lines of the text leading to a question show
// until the person opens it.
const chatLeadLines = 2

// chatAskTitle is the question as a title.
func chatAskTitle(th *ui.Theme, text string) layout.Widget {
	_, question := askParts(text)
	return th.Text(ui.TextSM, question).Weight(font.SemiBold).Wrapped().Layout
}

// chatAskText is what stands between the head and the options: the question of
// one of several, then what led to it, muted and held to chatLeadLines with a
// toggle when longer.
func chatAskText(gtx C, th *ui.Theme, q *chatQuiz, asks []api.ChatAsk) D {
	rows := make([]layout.FlexChild, 0, 4)
	if len(asks) > 1 {
		rows = append(rows, layout.Rigid(chatAskTitle(th, asks[q.step].Text)), ui.VGap(1))
	}
	if lead, _ := askParts(asks[q.step].Text); lead != "" {
		full := th.Text(ui.TextXS, lead).Muted().Wrapped()
		probe := op.Record(gtx.Ops)
		long := full.Layout(gtx).Size.Y > gtx.Sp(chatLeadLine)*chatLeadLines
		probe.Stop()
		shown := full
		if long && !q.leadOpen {
			shown.MaxLines = chatLeadLines
		}
		rows = append(rows, layout.Rigid(shown.Layout))
		if long {
			toggle := i18n.T("chat.question.more")
			if q.leadOpen {
				toggle = i18n.T("chat.question.less")
			}
			rows = append(rows, layout.Rigid(func(gtx C) D {
				return layout.Inset{Top: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
					return q.lead.Layout(gtx, th.Text(ui.TextXS, toggle).Muted().Layout)
				})
			}))
		}
	}
	if len(rows) == 0 {
		return D{}
	}
	rows = append(rows, ui.VGap(2))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// chatQuestionHead is the waiting dot, then the question and its short name,
// or a tab per ask of several, and the ✕ that declines, each centred on the
// head's first line.
func chatQuestionHead(gtx C, th *ui.Theme, q *chatQuiz, asks []api.ChatAsk, mark func(C, *ui.Theme) D) D {
	line := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min = image.Pt(0, gtx.Dp(chatAskHeadH))
			return layout.Center.Layout(gtx, w)
		})
	}
	row := make([]layout.FlexChild, 0, 2*len(asks)+5)
	if mark != nil {
		row = append(row, line(func(gtx C) D { return mark(gtx, th) }), ui.Gap(2))
	}
	if len(asks) == 1 {
		row = append(row, layout.Flexed(1, func(gtx C) D {
			return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, chatAskTitle(th, asks[0].Text))
		}))
		if h := asks[0].Header; h != "" {
			row = append(row, ui.Gap(2), line(th.Text(ui.TextXS, h).Muted().Layout))
		}
		row = append(row, ui.Gap(2))
	} else {
		for i, a := range asks {
			row = append(row, line(func(gtx C) D {
				return q.steps[i].Layout(gtx, func(gtx C) D { return chatAskTab(gtx, th, a.Header, i, q.done[i], i == q.step) })
			}), ui.Gap(1))
		}
		row = append(row, layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }))
	}
	decline := th.Button(&q.decline, "")
	decline.Icon, decline.Variant, decline.Size = icQuestionDecline, ui.VariantGhost, ui.SizeIconXS
	row = append(row, line(decline.Layout))
	return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Start}.Layout(gtx, row...)
	})
}

// chatAskTab is ask i's tab among several, a pill as a project tab is: its
// number, a check in its place once answered, and its header; the one on show
// is filled in Accent.
func chatAskTab(gtx C, th *ui.Theme, label string, i int, done, shown bool) D {
	mark := th.Text(ui.TextXS, strconv.Itoa(i+1)).Muted()
	if done {
		mark = th.Text(ui.TextXS, "✓").In(th.TonePass)
	}
	text := th.Text(ui.TextXS, label).Muted()
	if done || shown {
		text = text.In(th.Foreground)
	}
	row := []layout.FlexChild{layout.Rigid(mark.Layout)}
	if label != "" {
		row = append(row, ui.Gap(1.5), layout.Rigid(text.Layout))
	}
	return chatAskPill(gtx, th, shown, layout.Baseline, row...)
}

// chatAskPill is a tab of a waiting box, filled in Accent while on show.
func chatAskPill(gtx C, th *ui.Theme, shown bool, align layout.Alignment, row ...layout.FlexChild) D {
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			if !shown {
				return D{Size: gtx.Constraints.Min}
			}
			return ui.Fill(gtx, th.Accent, gtx.Metric.PxToDp(gtx.Constraints.Min.Y/2))
		},
		func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(0.5), Bottom: ui.Space(0.5)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: align}.Layout(gtx, row...)
			})
		})
}

// chatQuestionBody is the ask on show: its options, or a field when it has
// none.
func chatQuestionBody(gtx C, th *ui.Theme, q *chatQuiz, asks []api.ChatAsk) D {
	a := asks[q.step]
	if len(a.Options) == 0 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Textarea(&q.others[q.step], "").Layout),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D {
				// Enter sends from the field; the × above declines, as Esc does
				send := th.Button(&q.send, i18n.T("chat.composer.send"))
				send.Size, send.Variant, send.Keys = ui.SizeSM, ui.VariantPrimary, q.enterCap()
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(send.Layout))
			}),
		)
	}
	if hasPreview(a) {
		return chatOptionsWithPreview(gtx, th, q, a)
	}
	return chatOffers(gtx, th, q, a)
}

// enterCap is Send's key cap, shown while the card has the keys.
func (q *chatQuiz) enterCap() string {
	if q.away {
		return ""
	}
	return "↵"
}

func hasPreview(a api.ChatAsk) bool {
	for _, o := range a.Options {
		if o.Preview != "" {
			return true
		}
	}
	return false
}

// chatOffers is an ask's options, a row each, then its "Other…" field and,
// on one that takes several, Continue.
func chatOffers(gtx C, th *ui.Theme, q *chatQuiz, a api.ChatAsk) D {
	rows := make([]layout.FlexChild, 0, len(a.Options)+2)
	for j, o := range a.Options {
		rows = append(rows, layout.Rigid(func(gtx C) D { return chatOptionRow(gtx, th, q, a, j, o, !hasPreview(a)) }))
	}
	rows = append(rows, layout.Rigid(func(gtx C) D { return chatOtherRow(gtx, th, q, a) }))
	switch {
	case a.Multi:
		rows = append(rows, layout.Rigid(func(gtx C) D { return chatContinueBar(gtx, th, q, a) }))
	case q.others[q.step].Len() > 0:
		rows = append(rows, layout.Rigid(func(gtx C) D {
			send := th.Button(&q.send, i18n.T("chat.composer.send"))
			send.Size, send.Variant, send.Keys = ui.SizeSM, ui.VariantPrimary, q.enterCap()
			return chatQuizBar(gtx, send.Layout)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// chatOptionsWithPreview is the options at the left and the preview of the
// one the keys stand on at the right, in mono.
func chatOptionsWithPreview(gtx C, th *ui.Theme, q *chatQuiz, a api.ChatAsk) D {
	preview := ""
	if q.hot < len(a.Options) {
		preview = a.Options[q.hot].Preview
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(chatPreviewShare, func(gtx C) D { return chatOffers(gtx, th, q, a) }),
		ui.Gap(2),
		layout.Flexed(1-chatPreviewShare, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return ui.Fill(gtx, th.Background, ui.RadiusSM) },
				func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(ui.Space(2)).Layout(gtx, th.On(th.Background).Text(ui.TextXS, expandTabs(preview)).Mono().Wrapped().Layout)
				})
		}),
	)
}

// recommended is label without the mark the agent ends it with to recommend
// it, and whether it had it.
func recommended(label string) (string, bool) {
	rest, ok := strings.CutSuffix(strings.TrimSpace(label), chatRecommended)
	return strings.TrimSpace(rest), ok
}

// chatOptionRow is option j: its key (a box to mark, for several), its label,
// the recommendation and its description; the one the keys stand on is lit,
// with Enter's cap when Enter answers with it.
func chatOptionRow(gtx C, th *ui.Theme, q *chatQuiz, a api.ChatAsk, j int, o api.ChatOffer, described bool) D {
	click := &q.rows[q.step][j]
	return click.Layout(gtx, func(gtx C) D {
		lead := func(gtx C) D { return th.KeyCap(strconv.Itoa(j + 1)).Layout(gtx) }
		if a.Multi {
			// The row is the one target: a box taking the click too would mark
			// the option and the row's click unmark it, in the same press.
			lead = func(gtx C) D { return th.Checkbox(&q.marks[q.step][j]).Layout(gtx.Disabled()) }
		}
		lit := q.hot == j && !q.away
		label, rec := recommended(o.Label)
		return chatQuizRow(gtx, th, lit || click.Hovered(), lit && !a.Multi, lead, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, label).Weight(font.Medium).Layout),
						layout.Rigid(func(gtx C) D {
							if !rec {
								return D{}
							}
							return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("chat.question.recommended")).Muted().Layout)
						}),
					)
				}),
				layout.Rigid(func(gtx C) D {
					if !described || o.Description == "" {
						return D{}
					}
					return th.Text(ui.TextXS, o.Description).Muted().Wrapped().Layout(gtx)
				}),
			)
		})
	})
}

// chatOtherRow is the person's own answer, a bare field after the options
// whose placeholder reads as the row's label.
func chatOtherRow(gtx C, th *ui.Theme, q *chatQuiz, a api.ChatAsk) D {
	n := len(a.Options)
	field := &q.others[q.step]
	lead := func(gtx C) D { return th.KeyCap(strconv.Itoa(n + 1)).Layout(gtx) }
	if a.Multi {
		lead = func(gtx C) D { return D{Size: image.Pt(gtx.Dp(ui.Space(4)), 0)} }
	}
	hint := i18n.T("chat.question.write")
	if q.proposal {
		hint = i18n.T("chat.proposal.change")
	}
	lit := q.hot == n && !q.away || gtx.Focused(field)
	// Enter's cap is on the multi-choice Continue or the single choice's
	// Send under it, never on the field's row.
	return chatQuizRow(gtx, th, lit, false, lead, func(gtx C) D {
		in := th.Input(field, hint)
		in.Bare, in.Height = true, chatOtherHeight
		return layout.Inset{Left: -chatOtherPadX, Top: -chatOtherPadY, Bottom: -chatOtherPadY}.Layout(gtx, in.Layout)
	})
}

// chatContinueBar sends the marks of an ask that takes several, a button at
// the card's foot with their count; disabled while nothing is marked or
// written, wearing Enter's cap while the keys stand on it.
func chatContinueBar(gtx C, th *ui.Theme, q *chatQuiz, a api.ChatAsk) D {
	_, ready := q.draft(a)
	marked := 0
	for _, m := range q.marks[q.step] {
		if m.Value {
			marked++
		}
	}
	cont := th.Button(&q.send, i18n.T("chat.question.continue"))
	cont.Size, cont.Disabled, cont.Variant = ui.SizeSM, !ready, ui.VariantPrimary
	if q.hot == len(a.Options)+1 && !q.away {
		cont.Keys, cont.Lit = "↵", true
	}
	return chatQuizBar(gtx, func(gtx C) D {
		if marked == 0 {
			return cont.Layout(gtx)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, i18n.T("chat.question.marked", i18n.Args{"count": marked})).Muted().Layout),
			ui.Gap(2),
			layout.Rigid(cont.Layout),
		)
	})
}

// chatQuizBar is the card's foot, its action at the right.
func chatQuizBar(gtx C, action layout.Widget) D {
	return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
			layout.Rigid(action))
	})
}

// chatQuizRow is one row of options: lead, then content, on Accent while lit,
// and Enter's cap at its end when enter says Enter answers with it.
func chatQuizRow(gtx C, th *ui.Theme, lit, enter bool, lead, content layout.Widget) D {
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			if !lit {
				return D{Size: gtx.Constraints.Min}
			}
			return ui.Fill(gtx, th.Over(th.Accent), ui.RadiusLG)
		},
		func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(lead),
					ui.Gap(2),
					layout.Flexed(1, content),
					layout.Rigid(func(gtx C) D {
						if !enter {
							return D{}
						}
						return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.KeyCap("↵").Layout)
					}),
				)
			})
		})
}

// chatQuestionAnswered is a question once answered, as the person's message
// at the column's right: a line per ask, its header and its answer; declined,
// a muted word there.
func chatQuestionAnswered(gtx C, th *ui.Theme, asks []api.ChatAsk, r *api.ChatQReplied) D {
	if r.Declined {
		return layout.E.Layout(gtx, th.Text(ui.TextXS, i18n.T("chat.question.declined")).Muted().Layout)
	}
	maxW := int(float32(gtx.Constraints.Max.X) * chatUserShare)
	on := th.On(th.Accent)
	return layout.E.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = maxW
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Accent, ui.RadiusXL) },
			func(gtx C) D {
				return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2), Left: ui.Space(3), Right: ui.Space(3)}.Layout(gtx, func(gtx C) D {
					return chatAnswerLines(gtx, on, asks, r.Answers)
				})
			})
	})
}

// chatAnswerLines is a muted header and its answer, a line per ask.
func chatAnswerLines(gtx C, th *ui.Theme, asks []api.ChatAsk, answers []api.ChatAskAnswer) D {
	lines := make([]layout.FlexChild, 0, len(asks))
	for i, a := range asks {
		if i >= len(answers) {
			break
		}
		label := a.Header
		if label == "" {
			label = a.Text
		}
		lines = append(lines, layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextSM, i18n.T("chat.question.label", i18n.Args{"header": label})).Muted().Layout),
				ui.Gap(1.5),
				layout.Rigid(th.Text(ui.TextSM, answerText(answers[i])).Wrapped().Layout),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

// answerText is an ask's answer as the card reads it: the options picked, and
// the person's own words in quotes.
func answerText(a api.ChatAskAnswer) string {
	parts := append([]string(nil), a.Picked...)
	if a.Other != "" {
		parts = append(parts, i18n.T("chat.question.own", i18n.Args{"text": a.Other}))
	}
	return strings.Join(parts, chatAnswerJoin)
}

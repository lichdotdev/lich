package main

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icBotNoSpend = icons.Lucide("info")

// spendField is the bot's daily spend limit as typed: shown is the text the
// store's limit reads as, refused the text that was no limit, which stays in
// the field until it changes. turnOn sets again the one Resume switched off.
type spendField struct {
	widget.Editor
	focused        bool
	shown, refused string
	turnOn         ui.Clickable
}

func (f *spendField) invalid() bool { return f.refused != "" && f.Text() == f.refused }

func (f *spendField) fill(text string) {
	f.SetText(text)
	f.shown, f.refused = text, ""
}

// handleSpend saves the limit on Enter or on leaving the field, an empty one
// as no limit. A saved limit that holds nothing now is sent again as it reads
// on Enter or Turn on, never for only leaving the field.
func (t *botTab) handleSpend(gtx C, id string, spend api.BotSpend) {
	stored := spendLimitText(spend, i18n.Current())
	clicked := t.spend.turnOn.Clicked(gtx)
	if t.spend.turnOn.Pressed() {
		// The press takes the focus from the field: what was typed there is
		// saved once, by the click.
		return
	}
	left := t.committed(gtx, &t.spend.Editor, &t.spend.focused)
	off := spend.Off == api.SpendOffResumed || spend.Off == api.SpendOffUnitChanged
	again := off && (clicked || left && t.spend.focused)
	if text := strings.TrimSpace(t.spend.Text()); again || left && text != t.spend.shown {
		limit, ok := parseSpend(text, spend.Unit, i18n.Current())
		switch {
		case !ok:
			t.spend.refused = t.spend.Text()
		case !off && limit == spend.Limit && spend.LimitUnit == spend.Unit:
			t.spend.fill(stored)
		default:
			t.spend.shown, t.spend.refused = text, ""
			t.do(id, func(ctx context.Context, c *backend.Client) error {
				return c.SetBotSpendLimit(ctx, id, limit, spend.Unit)
			})
		}
	}
	if stored != t.spend.shown && !gtx.Focused(&t.spend.Editor) {
		t.spend.fill(stored)
	}
}

// spendRows are the daily spend limit in the unit the backend counts the bot
// in, or why it counts none. A backend older than the limit names neither.
func (t *botTab) spendRows(th *ui.Theme, kind string, spend api.BotSpend) []layout.Widget {
	l := i18n.Current()
	note := func(text string) layout.Widget {
		return func(gtx C) D {
			return th.Stat(gtx, func(gtx C) D { return icBotNoSpend.Layout(gtx, ui.Space(3.5), th.ToneWait) }, text, th.ToneWait)
		}
	}
	switch spend.Off {
	case api.SpendOffCostHidden:
		return []layout.Widget{note(i18n.T("bots.tab.spendCostHidden", i18n.Args{"provider": t.providers.nameOf(kind)}))}
	case api.SpendOffNotRecorded:
		return []layout.Widget{note(i18n.T("bots.tab.spendNotRecorded", i18n.Args{"provider": t.providers.nameOf(kind)}))}
	}
	var label, sentence, wrong, old string
	saved := spendAmount(spend.Limit, spend.LimitUnit, l)
	switch spend.Unit {
	case api.SpendTokens:
		label, wrong = i18n.T("bots.tab.dailyTokenLimit"), i18n.T("bots.tab.tokenLimitHint")
		sentence = i18n.T("bots.tab.tokensUsed", i18n.Args{"limit": "{limit}", "count": compactCount(int(spend.Used), l)})
		old = i18n.T("bots.tab.costLimitOff", i18n.Args{"limit": saved})
	case api.SpendUSD:
		label, wrong = i18n.T("bots.tab.dailyCostLimit"), i18n.T("bots.tab.costLimitHint")
		sentence = i18n.T("bots.tab.costUsed", i18n.Args{"limit": "{limit}", "cost": usageMoney(spend.Used)})
		old = i18n.T("bots.tab.tokenLimitOff", i18n.Args{"limit": saved})
	default:
		return nil
	}
	in := th.Input(&t.spend.Editor, i18n.T("bots.tab.noLimit"))
	in.Height, in.TextSize, in.Mono, in.Width = ui.Space(8), ui.TextXS, true, botLimitWidth
	field := inSentence(th, in.Layout, sentence)
	if t.spend.invalid() {
		in.Invalid = true
		field = func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(in.Layout), ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, wrong).In(th.Destructive).Wrapped().Layout))
		}
	}
	rows := []layout.Widget{labelledRow(th, label, field)}
	switch spend.Off {
	case api.SpendOffUnitChanged:
		rows = append(rows, note(old))
	case api.SpendOffResumed:
		on := th.Button(&t.spend.turnOn, i18n.T("bots.tab.spendTurnOn"))
		on.Variant, on.Size = ui.VariantSecondary, ui.SizeXS
		rows = append(rows, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, note(i18n.T("bots.tab.spendResumed"))), ui.Gap(2), layout.Rigid(on.Layout))
		})
	}
	return rows
}

// spendLimitText is the saved limit as its field shows it, "" for none or for
// one in a unit the bot is no longer counted in.
func spendLimitText(spend api.BotSpend, l i18n.Locale) string {
	if spend.Limit == 0 || spend.LimitUnit != spend.Unit {
		return ""
	}
	text := spendAmount(spend.Limit, spend.Unit, l)
	// A count the short form rounds is written whole: the field is the limit.
	if n, ok := parseSpend(text, spend.Unit, l); !ok || n != spend.Limit {
		return strconv.FormatFloat(spend.Limit, 'f', -1, 64)
	}
	return text
}

// spendAmount is a limit at a glance: "2M", "$5", "$2.50".
func spendAmount(n float64, unit string, l i18n.Locale) string {
	if unit != api.SpendUSD {
		return compactCount(int(n), l)
	}
	if n == math.Trunc(n) {
		return formatMoney(int64(n), 0, "USD", l)
	}
	return formatMoney(int64(math.Round(n*100)), 2, "USD", l)
}

var (
	spendNumber = regexp.MustCompile(`^(\d+([.,]\d+)?|[.,]\d+)$`)
	// spendSuffixes are compactCount's, in either case and as a Cyrillic
	// keyboard types them.
	spendSuffixes = map[string]float64{"k": 1e3, "m": 1e6, "b": 1e9, "к": 1e3, "м": 1e6}
	spendGrouped  = map[bool]*regexp.Regexp{
		false: regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`),
		true:  regexp.MustCompile(`^\d{1,3}(\.\d{3})+(,\d+)?$`),
	}
)

// parseSpend reads a limit as a person writes it, "2M", "500k", "1.5M",
// "2,000,000", "1,500k", "$5", 0 for an empty one; false for what is no limit in unit.
// Either decimal mark is taken, but where l groups thousands with one, three
// digits after it are thousands.
func parseSpend(text, unit string, l i18n.Locale) (float64, bool) {
	text = strings.ToLower(strings.Join(strings.Fields(text), ""))
	if text == "" {
		return 0, true
	}
	scale := 1.0
	if unit == api.SpendUSD {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "$"), "$")
	} else {
		for suffix, by := range spendSuffixes {
			if short, ok := strings.CutSuffix(text, suffix); ok {
				text, scale = short, by
				break
			}
		}
	}
	comma := decimalComma(l)
	if spendGrouped[comma].MatchString(text) {
		group := ","
		if comma {
			group = "."
		}
		text = strings.ReplaceAll(text, group, "")
	}
	if !spendNumber.MatchString(text) {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	if unit == api.SpendUSD {
		// Cents are the least the field shows.
		cents := math.Round(n * 100)
		return cents / 100, math.Abs(cents-n*100) < 1e-6
	}
	// 2.3 * 1e6 is 2299999.9999999995.
	tokens := math.Round(n * scale)
	return tokens, math.Abs(tokens-n*scale) < 1e-3
}

package main

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestParseSpend(t *testing.T) {
	const tok, usd = api.SpendTokens, api.SpendUSD
	for _, c := range []struct {
		text, unit string
		l          i18n.Locale
		want       float64
		ok         bool
	}{
		{"2M", tok, i18n.EN, 2e6, true},
		{"500k", tok, i18n.EN, 5e5, true},
		{" 1.5 m ", tok, i18n.EN, 1.5e6, true},
		{"2.3M", tok, i18n.EN, 2.3e6, true},
		{"1,5M", tok, i18n.PtBR, 1.5e6, true},
		{"1.5M", tok, i18n.PtBR, 1.5e6, true},
		{"2М", tok, i18n.RU, 2e6, true},
		{"2,000,000", tok, i18n.EN, 2e6, true},
		{"2.000.000", tok, i18n.PtBR, 2e6, true},
		{"1234567", tok, i18n.EN, 1234567, true},
		{"1,500k", tok, i18n.EN, 1.5e6, true},
		{"1.500k", tok, i18n.EN, 1500, true},
		{"1.500k", tok, i18n.PtBR, 1.5e6, true},
		{"1.500k", tok, i18n.ES, 1.5e6, true},
		{"1 500к", tok, i18n.RU, 1.5e6, true},
		{"1,234.5k", tok, i18n.EN, 1234500, true},
		{"1,50,0k", tok, i18n.EN, 0, false},
		{".5M", tok, i18n.EN, 5e5, true},
		{"$.50", usd, i18n.EN, 0.5, true},
		{"$.", usd, i18n.EN, 0, false},
		{"", tok, i18n.EN, 0, true},
		{"$5", usd, i18n.EN, 5, true},
		{"5", usd, i18n.EN, 5, true},
		{"5,50 $", usd, i18n.ES, 5.5, true},
		{"$1,200.50", usd, i18n.EN, 1200.5, true},
		{"0", tok, i18n.EN, 0, false},
		{"-5", tok, i18n.EN, 0, false},
		{"1.5", tok, i18n.EN, 0, false},
		{"lots", tok, i18n.EN, 0, false},
		{"M", tok, i18n.EN, 0, false},
		{"$5", tok, i18n.EN, 0, false},
		{"2M", usd, i18n.EN, 0, false},
		{"0.001", usd, i18n.EN, 0, false},
	} {
		got, ok := parseSpend(c.text, c.unit, c.l)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("parseSpend(%q, %s, %s) = %v %v, want %v %v", c.text, c.unit, c.l, got, ok, c.want, c.ok)
		}
	}
}

// What the field shows reads back as the limit saved, in every language.
func TestSpendLimitTextReadsBack(t *testing.T) {
	for _, l := range i18n.Locales {
		for _, s := range []api.BotSpend{
			{Limit: 2e6}, {Limit: 5e5}, {Limit: 1.5e6}, {Limit: 1234567}, {Limit: 999}, {Limit: 1000},
			{Limit: 5, Unit: api.SpendUSD}, {Limit: 2.5, Unit: api.SpendUSD}, {Limit: 1234.56, Unit: api.SpendUSD}, {Limit: 12000, Unit: api.SpendUSD},
		} {
			if s.Unit == "" {
				s.Unit = api.SpendTokens
			}
			s.LimitUnit = s.Unit
			text := spendLimitText(s, l)
			if got, ok := parseSpend(text, s.Unit, l); !ok || got != s.Limit {
				t.Errorf("%s: %v %s shows as %q, which reads %v %v", l, s.Limit, s.Unit, text, got, ok)
			}
		}
	}
}

// The settings draw the limit in the unit the backend names, or why there is
// none, and nothing for a backend that names neither.
func TestBotSpendRows(t *testing.T) {
	for name, c := range map[string]struct {
		spend api.BotSpend
		want  []string
		gone  []string
	}{
		"tokens":           {api.BotSpend{Unit: api.SpendTokens, Used: 1.3e6, Limit: 2e6, LimitUnit: api.SpendTokens}, []string{"Daily token limit", "tokens · 1.3M used today"}, []string{"Daily cost limit"}},
		"cost":             {api.BotSpend{Unit: api.SpendUSD, Used: 1.8, Limit: 5, LimitUnit: api.SpendUSD}, []string{"Daily cost limit", "$1.80 used today"}, []string{"Daily token limit"}},
		"cost hidden":      {api.BotSpend{Off: api.SpendOffCostHidden}, []string{"Cost is hidden, and claude reports no tokens: only runs a day holds this bot"}, []string{"Daily token limit", "Daily cost limit"}},
		"nothing recorded": {api.BotSpend{Off: api.SpendOffNotRecorded}, []string{"claude reports no tokens or cost: only runs a day holds this bot"}, []string{"Daily token limit", "Daily cost limit"}},
		"cost now":         {api.BotSpend{Unit: api.SpendUSD, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffUnitChanged}, []string{"Daily cost limit", "The 2M token limit is off: its agent now reports cost"}, nil},
		"tokens now":       {api.BotSpend{Unit: api.SpendTokens, Limit: 5, LimitUnit: api.SpendUSD, Off: api.SpendOffUnitChanged}, []string{"Daily token limit", "The $5 limit is off: its agent now reports tokens"}, nil},
		"resumed":          {api.BotSpend{Unit: api.SpendTokens, Used: 3e6, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffResumed}, []string{"Daily token limit", "Off until midnight: you resumed this bot", "Turn on"}, nil},
		"an older backend": {api.BotSpend{}, []string{"Daily limit"}, []string{"Daily token limit", "Daily cost limit"}},
	} {
		t.Run(name, func(t *testing.T) {
			tab, rig, _ := pageRig(t, image.Pt(484, 1000), api.Bot{SessionID: "s1", Role: "Lead", Look: "king", DailyLimit: 48, Spend: c.spend})
			tab.openSettings()
			rig.frame()
			for _, want := range c.want {
				if !rig.shows(want) {
					t.Errorf("drew %q, want %q", rig.drawn(), want)
				}
			}
			for _, gone := range c.gone {
				if rig.shows(gone) {
					t.Errorf("drew %q", gone)
				}
			}
		})
	}
}

func TestPausedBySpendNamesTheLimit(t *testing.T) {
	now := time.Now()
	for want, spend := range map[string]api.BotSpend{
		"Paused until midnight · 2M tokens today": {Limit: 2e6, LimitUnit: api.SpendTokens},
		"Paused until midnight · $5 today":        {Limit: 5, LimitUnit: api.SpendUSD},
	} {
		bot := api.Bot{PausedUntil: now.Add(time.Hour).Unix(), PausedReason: api.PausedSpend, Spend: spend}
		if got := new(botTab).stateOf(testTheme(), bot, sessionView{}, now); got.text != want || got.ink != testTheme().ToneWait {
			t.Errorf("state = %+v, want %q in amber", got, want)
		}
	}
}

// The field saves on leaving it, keeps what is no limit with why, and empties
// into no limit.
func TestSpendFieldSavesAndRefuses(t *testing.T) {
	bot := api.Bot{SessionID: "s1", Role: "Lead", Look: "king", DailyLimit: 48, Spend: api.BotSpend{Unit: api.SpendTokens, Limit: 2e6, LimitUnit: api.SpendTokens}}
	c, calls := botCalls(t)
	tab := &botTab{providers: newProviderBook(nil, func() {}), client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {}}
	tab.follow("s1", bot)
	var focus *widget.Editor
	refocus := false
	rig := newFrameRig(image.Pt(480, 200), func(gtx C, th *ui.Theme) {
		if refocus {
			gtx.Execute(key.FocusCmd{Tag: focus})
			refocus = false
		}
		tab.handle(gtx, "s1", bot)
		ui.Stack(1, tab.spendRows(th, "claude", bot.Spend)...)(gtx)
	})
	typed := func(text string) {
		t.Helper()
		for _, to := range []*widget.Editor{&tab.spend.Editor, nil} {
			focus, refocus = to, true
			rig.frame()
			rig.frame()
			if to != nil {
				tab.spend.SetText(text)
			}
		}
		rig.frame()
	}
	rig.frame()
	if got := tab.spend.Text(); got != "2M" {
		t.Fatalf("field %q, want 2M", got)
	}
	typed("lots")
	if tab.spend.Text() != "lots" || !tab.spend.invalid() || !rig.shows("Write a number, like 50M") || len(calls()) != 0 {
		t.Fatalf("field %q, drew %q, calls %q: want the text kept with why, nothing sent", tab.spend.Text(), rig.drawn(), calls())
	}
	typed("500k")
	waitCall(t, calls, api.BotsSetSpendLimit.Name+` [{"sessionId":"s1","limit":500000,"unit":"tokens"}]`)
	bot.Spend.Limit = 5e5
	rig.frame()
	if tab.spend.Text() != "500k" && tab.spend.Text() != "500K" || tab.spend.invalid() {
		t.Fatalf("field %q after the save", tab.spend.Text())
	}
	typed("500000")
	if got := tab.spend.Text(); got != "500K" || len(calls()) != 1 {
		t.Fatalf("field %q calls %q, want the same limit sent once", got, calls())
	}
	typed("")
	waitCall(t, calls, api.BotsSetSpendLimit.Name+` [{"sessionId":"s1","limit":0,"unit":"tokens"}]`)
	if n := len(slices.Compact(calls())); n != 2 {
		t.Errorf("calls %q, want two", calls())
	}
}

// A limit Resume switched off, or one in a unit gone, is sent again when it is
// submitted, and never for only passing through the field.
func TestSpendFieldSetsAgainALimitThatIsOff(t *testing.T) {
	resumed := api.BotSpend{Unit: api.SpendTokens, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffResumed}
	holds := resumed
	holds.Off = ""
	changed := api.BotSpend{Unit: api.SpendUSD, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffUnitChanged}
	const twoM = `[{"sessionId":"s1","limit":2000000,"unit":"tokens"}]`
	for name, c := range map[string]struct {
		spend api.BotSpend
		typed string
		enter bool
		want  string
	}{
		"resumed, Enter":              {resumed, "", true, twoM},
		"resumed, the same typed":     {resumed, "2M", true, twoM},
		"resumed, the same in digits": {resumed, "2000000", false, twoM},
		"resumed, only visited":       {resumed, "", false, ""},
		"holds, Enter":                {holds, "", true, ""},
		"holds, the same typed":       {holds, "2M", false, ""},
		"unit changed, Enter":         {changed, "", true, `[{"sessionId":"s1","limit":0,"unit":"usd"}]`},
		"unit changed, only visited":  {changed, "", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			bot := api.Bot{SessionID: "s1", Role: "Lead", Look: "king", DailyLimit: 48, Spend: c.spend}
			client, calls := botCalls(t)
			tab := &botTab{providers: newProviderBook(nil, func() {}), client: func(string) *backend.Client { return client }, ctx: t.Context(), fail: func(error) {}}
			tab.follow("s1", bot)
			rig := newFrameRig(image.Pt(480, 200), func(gtx C, th *ui.Theme) {
				tab.handle(gtx, "s1", bot)
				ui.Stack(1, tab.spendRows(th, "claude", bot.Spend)...)(gtx)
			})
			rig.frame()
			rig.focus(&tab.spend.Editor)
			rig.press(key.NameRightArrow)
			if c.typed != "" {
				rig.router.Queue(key.EditEvent{Range: key.Range{End: tab.spend.Len()}, Text: c.typed})
				rig.frame()
				if got := tab.spend.Text(); got != c.typed {
					t.Fatalf("field %q, want %q typed", got, c.typed)
				}
			}
			if c.enter {
				rig.press(key.NameReturn)
			}
			rig.focus(nil)
			rig.frame()
			if c.want != "" {
				waitCall(t, calls, api.BotsSetSpendLimit.Name+" "+c.want)
			}
			time.Sleep(20 * time.Millisecond)
			if got := calls(); len(got) != min(len(c.want), 1) {
				t.Errorf("calls %q, want %q alone", got, c.want)
			}
		})
	}
}

// Turn on sends the saved limit in its unit, or the one typed and not saved
// yet, once.
func TestTurnOnSetsTheLimitAgain(t *testing.T) {
	tokens := api.BotSpend{Unit: api.SpendTokens, Used: 3e6, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffResumed}
	cost := api.BotSpend{Unit: api.SpendUSD, Used: 1, Limit: 12.5, LimitUnit: api.SpendUSD, Off: api.SpendOffResumed}
	for name, c := range map[string]struct {
		spend api.BotSpend
		typed string
		want  string
	}{
		"tokens, past it":        {tokens, "", `[{"sessionId":"s1","limit":2000000,"unit":"tokens"}]`},
		"cost, below it":         {cost, "", `[{"sessionId":"s1","limit":12.5,"unit":"usd"}]`},
		"another typed just now": {tokens, "80M", `[{"sessionId":"s1","limit":80000000,"unit":"tokens"}]`},
	} {
		t.Run(name, func(t *testing.T) {
			bot := api.Bot{SessionID: "s1", Role: "Lead", Look: "king", DailyLimit: 48, Spend: c.spend}
			client, calls := botCalls(t)
			tab := &botTab{providers: newProviderBook(nil, func() {}), client: func(string) *backend.Client { return client }, ctx: t.Context(), fail: func(error) {}}
			tab.follow("s1", bot)
			rig := newFrameRig(image.Pt(480, 200), func(gtx C, th *ui.Theme) {
				tab.handle(gtx, "s1", bot)
				ui.Stack(1, tab.spendRows(th, "claude", bot.Spend)...)(gtx)
			})
			rig.frame()
			if c.typed != "" {
				rig.focus(&tab.spend.Editor)
				rig.router.Queue(key.EditEvent{Range: key.Range{End: tab.spend.Len()}, Text: c.typed})
				rig.frame()
			}
			rig.clickLabel(t, "Turn on")
			rig.frame()
			waitCall(t, calls, api.BotsSetSpendLimit.Name+" "+c.want)
			time.Sleep(20 * time.Millisecond)
			if got := calls(); len(got) != 1 {
				t.Errorf("calls %q, want one", got)
			}
			bot.Spend.Off = ""
			rig.frame()
			if rig.shows("Turn on") || rig.shows("Off until midnight: you resumed this bot") {
				t.Error("the limit is on and still reads off")
			}
		})
	}
}

// In the narrowest dock the words give way and Turn on stays as wide as it is
// with room, in every language.
func TestTurnOnStaysWholeInTheNarrowDock(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	const dock = 288
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		tab := &botTab{}
		at := func(width int) (words, button image.Rectangle) {
			rig := newFrameRig(image.Pt(width, 400), func(gtx C, th *ui.Theme) {
				gtx.Constraints.Min = image.Point{}
				tab.spendRows(th, "claude", api.BotSpend{Unit: api.SpendTokens, Limit: 2e6, LimitUnit: api.SpendTokens, Off: api.SpendOffResumed})[1](gtx)
			})
			rig.frame()
			for _, n := range rig.nodes() {
				switch n.Desc.Label {
				case i18n.T("bots.tab.spendResumed"):
					words = n.Desc.Bounds
				case i18n.T("bots.tab.spendTurnOn"):
					button, _ = rig.smallestClickAt(n.Desc.Bounds.Min.Add(image.Pt(1, 1)))
				}
			}
			return words, button
		}
		_, roomy := at(900)
		words, button := at(dock)
		if words.Empty() || button.Empty() || button.Dx() != roomy.Dx() || button.Max.X != dock || words.Max.X > button.Min.X {
			t.Errorf("%s: words %v, button %v in %d, want it %d wide", l, words, button, dock, roomy.Dx())
		}
	}
}

// What to write instead stays beside the field in the narrowest dock, and goes
// onto as many lines as it needs, in every language and for either limit. The
// row grows past its field only from the third line on, so the wrap is measured
// where every hint takes three.
func TestSpendHintWrapsBesideItsField(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, l := range i18n.Locales {
		for unit, key := range map[string]string{api.SpendTokens: "bots.tab.tokenLimitHint", api.SpendUSD: "bots.tab.costLimitHint"} {
			i18n.SetCurrent(l)
			tab := &botTab{}
			tab.spend.SetText("lots")
			tab.spend.refused = "lots"
			height := 0
			at := func(width int) *frameRig {
				rig := newFrameRig(image.Pt(width, 400), func(gtx C, th *ui.Theme) {
					gtx.Constraints.Min = image.Point{}
					height = tab.spendRows(th, "claude", api.BotSpend{Unit: unit})[0](gtx).Size.Y
				})
				rig.frame()
				return rig
			}
			const dock = 288
			found := false
			for _, n := range at(dock).nodes() {
				if b := n.Desc.Bounds; n.Desc.Label == i18n.T(key) {
					found = b.Min.X == int(botLimitWidth)+8 && b.Max.X <= dock+1
				}
			}
			if !found {
				t.Errorf("%s: %q is not beside the field inside the dock", l, i18n.T(key))
			}
			narrow := height
			if at(int(botLimitWidth) + 48); height <= narrow {
				t.Errorf("%s: %q keeps the row %d tall with no room, want more lines", l, i18n.T(key), height)
			}
		}
	}
}

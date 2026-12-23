package bots

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"strconv"
	"time"

	"github.com/lichdotdev/lich/api"
)

func (s *Service) spends(now time.Time) (map[string]api.BotSpend, error) {
	return s.store.BotSpends(now.Format(time.DateOnly))
}

// overSpend is whether a bot's limit holds it and is reached.
func overSpend(b api.BotSpend) bool {
	return b.Limit > 0 && b.Off == "" && b.Used >= b.Limit
}

// pauseOverSpend pauses a bot that spent its daily limit until the next local
// midnight, and is whether it did.
func (s *Service) pauseOverSpend(bot string, now time.Time) bool {
	spends, err := s.spends(now)
	if err != nil {
		slog.Warn("bots: read what the bots spent", "err", err)
		return false
	}
	spend := spends[bot]
	if !overSpend(spend) {
		return false
	}
	s.pauseForToday(bot, startOfDay(now), api.PausedSpend, fmt.Sprintf("daily limit of %s reached", spendText(spend.Limit, spend.Unit)))
	return true
}

func spendText(amount float64, unit string) string {
	if unit == api.SpendUSD {
		return fmt.Sprintf("$%.2f", amount)
	}
	return strconv.FormatFloat(amount, 'f', 0, 64) + " tokens"
}

// SetSpendLimit sets what a bot may spend a day before its routines pause, in
// the unit its sessions record; 0 turns it off. One the bot is already past
// pauses it at once, unless something else holds it already.
func (s *Service) SetSpendLimit(_ context.Context, o api.SetBotSpendLimitOptions) (api.None, error) {
	now := s.now()
	spends, err := s.spends(now)
	if err != nil {
		return api.None{}, err
	}
	spend, ok := spends[o.SessionID]
	if !ok {
		return api.None{}, fmt.Errorf("session %q is no bot", o.SessionID)
	}
	if o.Limit == 0 {
		o.Unit = ""
	} else if err := checkSpendLimit(o, spend, providerName(s.store.SessionKind(o.SessionID))); err != nil {
		return api.None{}, err
	}
	if err := s.store.SetBotSpendLimit(o.SessionID, o.Limit, o.Unit); err != nil {
		return api.None{}, err
	}
	bot, _, err := s.store.Bot(o.SessionID)
	if err != nil {
		return api.None{}, err
	}
	if bot.PausedUntil > now.Unix() || !s.pauseOverSpend(o.SessionID, now) {
		s.emitBots()
	}
	return api.None{}, nil
}

// checkSpendLimit refuses a limit lich could not hold the bot to.
func checkSpendLimit(o api.SetBotSpendLimitOptions, spend api.BotSpend, provider string) error {
	switch {
	case spend.Off == api.SpendOffCostHidden:
		return fmt.Errorf("%s records only its cost, and the session cost readout (usage.cost) is off: turn it on, or limit the runs a day", provider)
	case spend.Unit == "":
		return fmt.Errorf("%s records no tokens and no cost: only the runs a day can be limited", provider)
	case o.Unit != spend.Unit:
		return fmt.Errorf("this bot's spend is recorded in %q, so its daily limit cannot be in %q", spend.Unit, o.Unit)
	case o.Limit < 0:
		return errors.New("a daily spend limit is above zero, or zero for none")
	case o.Unit == api.SpendTokens && o.Limit != math.Trunc(o.Limit):
		return errors.New("a daily token limit is a whole number of tokens")
	}
	return nil
}

// noteSpend sends the bots again once what one spent today, or what its limit
// is held to, is not what the last tick saw.
func (s *Service) noteSpend(now time.Time) {
	spends, err := s.spends(now)
	if err != nil {
		slog.Warn("bots: read what the bots spent", "err", err)
		return
	}
	s.mu.Lock()
	same := maps.Equal(spends, s.spent)
	s.spent = spends
	s.mu.Unlock()
	if !same {
		s.emitBots()
	}
}

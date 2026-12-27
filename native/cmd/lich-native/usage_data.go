package main

import (
	"context"
	"log"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
)

const (
	usageWeekDays = 7
	// usageDailyMost is the longest period the chart draws a pair of bars a day
	// for; a longer one is read a week at a time.
	usageDailyMost = 30
)

// usageRead is one answer to a choice of period and project: the report, what
// it is compared with, and whether the first one has landed.
type usageRead struct {
	report api.UsageReport
	// before is the report of as many days right before the period, empty when
	// since is.
	before api.UsageReport
	// since is the first day lich has on record before the period, "" for none
	// or when what comes before could not be read.
	since    string
	from, to time.Time
	// weeks are a long period's weeks, each read on its own: the daily figures
	// cannot say how many sessions a week had.
	weeks  []usageBucket
	seq    int
	loaded bool
	err    error
}

// usageBucket is one pair of the chart's bars: a day or a week, and the one
// as many days before as the period is long.
type usageBucket struct {
	from, to    time.Time
	now, before api.UsageFigures
	compared    bool
}

// empty is a read that answered with nothing counted.
func (r usageRead) empty() bool {
	return r.loaded && r.err == nil && r.report.Total.Sessions == 0
}

func (r usageRead) days() int { return int(r.to.Sub(r.from)/(24*time.Hour)) + 1 }

// comparable is whether lich was already recording on the first day of the
// period before: short of that, a rise would be days it never saw.
func (r usageRead) comparable() bool {
	return r.since != "" && r.since <= r.from.AddDate(0, 0, -r.days()).Format(time.DateOnly)
}

// change is the total against the period before, in whole percent; ok false
// where there is nothing to compare it with.
func (r usageRead) change(m usageMetric) (percent int, ok bool) {
	was := m.of(r.before.Total)
	if !r.comparable() || was <= 0 {
		return 0, false
	}
	return int(math.Round((m.of(r.report.Total) - was) / was * 100)), true
}

// recorded is whether the whole of the bucket's days before are on record.
func (r usageRead) recorded(b usageBucket) bool {
	return r.since != "" && b.from.AddDate(0, 0, -r.days()).Format(time.DateOnly) >= r.since
}

func (r usageRead) buckets() []usageBucket {
	if r.weeks != nil {
		return r.weeks
	}
	before := r.from.AddDate(0, 0, -r.days())
	now := usageDays(r.report.Days, r.from, r.to)
	was := usageDays(r.before.Days, before, r.from.AddDate(0, 0, -1))
	out := usageSpans(r.from, r.to, 1)
	for i := range out {
		out[i].now = now[i].UsageFigures
		if out[i].compared = r.recorded(out[i]); out[i].compared {
			out[i].before = was[i].UsageFigures
		}
	}
	return out
}

// usageSpans cuts from..to into spans of size days counted back from to, so
// the oldest is the short one.
func usageSpans(from, to time.Time, size int) []usageBucket {
	var out []usageBucket
	for end := to; !end.Before(from); end = end.AddDate(0, 0, -size) {
		start := end.AddDate(0, 0, 1-size)
		if start.Before(from) {
			start = from
		}
		out = append(out, usageBucket{from: start, to: end})
	}
	slices.Reverse(out)
	return out
}

// fetchRead reads what the screen draws for opts, whose period is from..to.
// Only the report itself failing fails the read: without what comes before,
// the figures stand alone.
func (s *usageScreen) fetchRead(opts api.UsageReportOptions, from, to time.Time) usageRead {
	read := usageRead{from: from, to: to, loaded: true}
	read.report, read.err = s.fetch(s.ctx, opts)
	if read.err != nil {
		return read
	}
	s.compare(&read, opts.Project)
	if read.days() > usageDailyMost {
		read.weeks, read.err = s.fetchWeeks(s.ctx, read, opts.Project)
	}
	return read
}

// compare fills in the period before. The first day on record is every
// project's: it says since when lich records, not since when this one spends.
func (s *usageScreen) compare(read *usageRead, project string) {
	last := read.from.AddDate(0, 0, -1).Format(time.DateOnly)
	history, err := s.fetch(s.ctx, api.UsageReportOptions{To: last})
	if err != nil {
		log.Printf("usage: read what is on record: %v", err)
		return
	}
	if len(history.Days) == 0 {
		return
	}
	first := read.from.AddDate(0, 0, -read.days()).Format(time.DateOnly)
	before, err := s.fetch(s.ctx, api.UsageReportOptions{From: first, To: last, Project: project})
	if err != nil {
		log.Printf("usage: read the period before: %v", err)
		return
	}
	read.before, read.since = before, history.Days[0].Key
}

func (s *usageScreen) fetchWeeks(ctx context.Context, read usageRead, project string) ([]usageBucket, error) {
	total := func(from, to time.Time) (api.UsageFigures, error) {
		r, err := s.fetch(ctx, api.UsageReportOptions{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Project: project})
		return r.Total, err
	}
	weeks := usageSpans(read.from, read.to, usageWeekDays)
	for i := range weeks {
		w := &weeks[i]
		var err error
		if w.now, err = total(w.from, w.to); err != nil {
			return nil, err
		}
		if !read.recorded(*w) {
			continue
		}
		back := -read.days()
		if w.before, err = total(w.from.AddDate(0, 0, back), w.to.AddDate(0, 0, back)); err != nil {
			log.Printf("usage: read the week before: %v", err)
			continue
		}
		w.compared = true
	}
	return weeks, nil
}

// usageMetric is what the chart counts.
type usageMetric int

const (
	usageByCost usageMetric = iota
	usageByTokens
	usageBySessions
	usageByHandsOn
)

// usageMetrics are the choices a report offers: no cost where none is counted.
func usageMetrics(r api.UsageReport) []usageMetric {
	all := []usageMetric{usageByCost, usageByTokens, usageBySessions, usageByHandsOn}
	if !usageCostShown(r) {
		return all[1:]
	}
	return all
}

// metricFor is the choice made, or Tokens while it is a cost r does not have.
func (s *usageScreen) metricFor(r api.UsageReport) usageMetric {
	if s.metric == usageByCost && !usageCostShown(r) {
		return usageByTokens
	}
	return s.metric
}

// of is f's figure: cents, tokens, sessions or seconds.
func (m usageMetric) of(f api.UsageFigures) float64 {
	switch m {
	case usageByCost:
		return f.CostUSD * 100
	case usageByTokens:
		return float64(usageTokens(f))
	case usageBySessions:
		return float64(f.Sessions)
	}
	return float64(f.HandsOnSeconds)
}

func (m usageMetric) label() string {
	return i18n.T([]string{"usage.stat.cost", "usage.stat.tokens", "usage.stat.sessions", "usage.stat.handsOn"}[m])
}

func (m usageMetric) format(v float64) string {
	switch m {
	case usageByCost:
		return usageMoney(v / 100)
	case usageByTokens:
		return usageCount(int64(v))
	case usageBySessions:
		return strconv.Itoa(int(v))
	}
	return usageHandsOn(int64(v))
}

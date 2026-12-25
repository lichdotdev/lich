package main

import (
	"context"
	"log"
	"sync"

	"github.com/lichdotdev/lich/native/backend"
)

// closedProjects is the projects closed earlier, as the window knows them: one
// answer per search term, read by the open-project menu (the plain list) and by
// the command palette (whatever it searches). Entries are fetched on the first
// read. The backend says when the list changed (project-closed, project-added,
// project-opened) and the model marks everything stale; the next read of each
// term fetches again, and until it lands the held answer stays on screen.
//
// Only the plain list and the palette's current term are kept: the palette
// types its way through terms and an answer for each would only pile up.
type closedProjects struct {
	client     *backend.Client
	invalidate func()
	// here is the closed projects only the window knows, offered first.
	here func(term string) []backend.RecentProject

	mu      sync.Mutex
	gen     int
	entries map[string]*closedEntry
}

type closedEntry struct {
	// gen is the generation the answer was asked for. A failed ask settles it
	// too, so a backend that is refusing is asked once per change, not once
	// per frame.
	gen      int
	tried    bool
	fetching bool
	answer   closedAnswer
}

func newClosedProjects(c *backend.Client, invalidate func()) *closedProjects {
	return &closedProjects{client: c, invalidate: invalidate, entries: map[string]*closedEntry{}}
}

// stale marks every held answer out of date.
func (b *closedProjects) stale() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.gen++
}

// read answers what is held for term, empty until the first fetch lands, and
// starts a fetch when the answer is not for the current generation.
func (b *closedProjects) read(term string) closedAnswer {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.entries[term]
	if e == nil {
		if term != "" {
			for held := range b.entries {
				if held != "" {
					delete(b.entries, held)
				}
			}
		}
		e = &closedEntry{}
		b.entries[term] = e
	}
	if !e.fetching && (!e.tried || e.gen != b.gen) {
		e.fetching, e.tried, e.gen = true, true, b.gen
		go b.fetch(term, e)
	}
	return e.answer
}

func (b *closedProjects) fetch(term string, e *closedEntry) {
	answer, err := fetchClosed(context.Background(), b.client, term, func(own closedAnswer) { b.first(term, e, own) })
	if err != nil {
		log.Printf("closed projects: %v", err)
	}
	b.mu.Lock()
	e.fetching = false
	if err == nil {
		e.answer = b.withHere(term, answer)
		e.answer.landed = true
	}
	b.mu.Unlock()
	b.invalidate()
}

// first shows this computer's page while the servers have yet to answer,
// where nothing is held: a held answer keeps their rows until the new one.
func (b *closedProjects) first(term string, e *closedEntry, own closedAnswer) {
	b.mu.Lock()
	if e.answer.rows == nil {
		e.answer = b.withHere(term, own)
	}
	b.mu.Unlock()
	b.invalidate()
}

// withHere puts the closed projects only the window knows before a's.
func (b *closedProjects) withHere(term string, a closedAnswer) closedAnswer {
	if b.here != nil {
		here := b.here(term)
		a.rows = append(here, a.rows...)
		a.total += len(here)
	}
	return a
}

func fetchClosed(ctx context.Context, c *backend.Client, term string, first func(closedAnswer)) (closedAnswer, error) {
	rows, err := c.RecentProjectsAsAnswered(ctx, term, func(own []backend.RecentProject) {
		first(closedAnswer{rows: own, total: len(own), missing: missingAmong(ctx, c, own)})
	})
	if err != nil {
		return closedAnswer{}, err
	}
	a := closedAnswer{rows: rows, total: len(rows)}
	// What the count and the filesystem say is what a row says about itself,
	// and a failed check must not cost the palette its entries.
	if n, err := c.ClosedProjectCountMatching(ctx, term); err != nil {
		log.Printf("count closed projects: %v", err)
	} else {
		a.total = n
	}
	a.missing = missingAmong(ctx, c, rows)
	return a, nil
}

// missingAmong are the paths of rows whose directory is gone.
func missingAmong(ctx context.Context, c *backend.Client, rows []backend.RecentProject) map[string]bool {
	if len(rows) == 0 {
		return nil
	}
	paths := make([]string, len(rows))
	for i, r := range rows {
		paths[i] = r.Path
	}
	gone, err := c.MissingPaths(ctx, paths)
	if err != nil {
		log.Printf("check closed project paths: %v", err)
	}
	missing := map[string]bool{}
	for _, path := range gone {
		missing[path] = true
	}
	return missing
}

package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// catalogURL is a var so a rig can be built reading a local one (-ldflags -X).
var catalogURL = "https://raw.githubusercontent.com/lichdotdev/bots/main/catalog.json"

const (
	// catalogFormat is the newest catalog.json format this lich reads.
	catalogFormat   = 1
	maxCatalogBytes = 1 << 20
	catalogTimeout  = 30 * time.Second
	// What a template's words may measure, past what validate and validRole
	// hold a routine and a role to.
	categoryLimit      = 40
	templateLineLimit  = 120
	templateRoutineMax = 8
	filterLimit        = 100
)

// Catalog asks the server for catalog.json, unless it says the copy held is
// current. A read that fails, or a catalog this lich cannot read, keeps that
// copy; the error is the answer only when there is none.
func (s *Service) Catalog(ctx context.Context, _ api.None) (api.BotCatalog, error) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	cat, tag, err := s.fetchCatalog(ctx)
	if cat != nil {
		s.catalog, s.catalogTag = cat, tag
	}
	if s.catalog == nil {
		return api.BotCatalog{}, err
	}
	if err != nil {
		slog.Warn("bots: read the catalog", "err", err)
	}
	return *s.catalog, nil
}

// fetchCatalog is nil with no error when the copy held is current.
func (s *Service) fetchCatalog(ctx context.Context) (*api.BotCatalog, string, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.catalogURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "lich")
	if s.catalog != nil && s.catalogTag != "" {
		req.Header.Set("If-None-Match", s.catalogTag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified {
		return nil, "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var body bytes.Buffer
	n, err := io.Copy(&body, io.LimitReader(resp.Body, maxCatalogBytes+1))
	if err != nil {
		return nil, "", err
	}
	if n > maxCatalogBytes {
		return nil, "", fmt.Errorf("larger than the %d MiB lich accepts", maxCatalogBytes>>20)
	}
	cat, err := parseCatalog(body.Bytes())
	if err != nil {
		return nil, "", err
	}
	return cat, resp.Header.Get("ETag"), nil
}

// parseCatalog reads each template on its own: one that does not hold is left
// out and the rest stay.
func parseCatalog(raw []byte) (*api.BotCatalog, error) {
	var file struct {
		FormatVersion int               `json:"formatVersion"`
		Bots          []json.RawMessage `json:"bots"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("not a bot catalog: %w", err)
	}
	if file.FormatVersion < 1 || file.FormatVersion > catalogFormat {
		return nil, fmt.Errorf("format %d is not one this lich reads (up to %d)", file.FormatVersion, catalogFormat)
	}
	cat := &api.BotCatalog{FormatVersion: file.FormatVersion, Bots: []api.BotTemplate{}}
	seen := map[string]bool{}
	for i, entry := range file.Bots {
		var t api.BotTemplate
		err := json.Unmarshal(entry, &t)
		if err == nil {
			err = checkTemplate(t)
		}
		if err == nil && seen[t.ID] {
			err = errors.New("its id is taken")
		}
		if err != nil {
			slog.Warn("bots: leave a template out of the catalog", "index", i, "id", t.ID, "err", err)
			continue
		}
		seen[t.ID] = true
		cat.Bots = append(cat.Bots, t)
	}
	return cat, nil
}

func checkTemplate(t api.BotTemplate) error {
	for _, f := range []struct {
		name, value string
		limit       int
	}{
		{"id", t.ID, routineNameLimit}, {"name", t.Name, routineNameLimit}, {"role", t.Role, roleLimit},
		{"category", t.Category, categoryLimit}, {"line", t.Line, templateLineLimit},
	} {
		if err := checkLineOfText(f.value, f.limit); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}
	switch {
	case !slices.Contains(api.Looks, t.Look):
		return fmt.Errorf("no look %q", t.Look)
	case strings.TrimSpace(t.Instructions) == "" || len(t.Instructions) > promptLimit || hidesText(t.Instructions):
		return fmt.Errorf("instructions are plain text of at most %d bytes", promptLimit)
	case len(t.Routines) > templateRoutineMax:
		return fmt.Errorf("more than %d routines", templateRoutineMax)
	}
	for _, r := range t.Routines {
		if err := checkTemplateRoutine(r); err != nil {
			return fmt.Errorf("routine %q: %w", r.Name, err)
		}
	}
	return nil
}

func checkTemplateRoutine(r api.TemplateRoutine) error {
	if err := checkLineOfText(r.Name, routineNameLimit); err != nil {
		return err
	}
	if hidesText(r.Prompt) || hidesText(r.Filter.Base) || hidesText(r.Filter.Label) ||
		len(r.Filter.Base) > filterLimit || len(r.Filter.Label) > filterLimit {
		return errors.New("its prompt and filter are plain text")
	}
	return validate(r.Routine(""))
}

func checkLineOfText(s string, limit int) error {
	if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > limit || strings.ContainsAny(s, "\n\t") || hidesText(s) {
		return fmt.Errorf("one line of at most %d characters", limit)
	}
	return nil
}

// hidesText is whether s holds a character the screen would not show, such as
// a bidirectional override: what the person reads must be what the agent does.
func hidesText(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Variation_Selector))
	})
}

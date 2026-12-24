// Package botenv keeps the environment variables the person gives a bot. The
// values live in a file of their own in lich's config directory, never in
// lich.db, which backups copy: owner-only, and hidden from every sandbox with
// the rest of that directory. A value leaves here only through Environ, for the
// spawn of the bot's agent, and no error names one.
package botenv

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/profilestore"
)

const (
	fileName = "bot-env.json"
	// devFileName goes with lich-dev.db (internal/store, databasePath): Sweep
	// against another database would erase the values of the bots it lacks.
	devFileName = "bot-env-dev.json"
)

type variable struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       string `json:"value"`
}

// Store is the file, holding each bot's variables under its env id
// (store.EnsureBotEnvID), which stays the bot's when its session changes.
type Store struct {
	mu   sync.Mutex
	path string
}

// New is the store in dir, lich's own config directory.
func New(dir string) *Store {
	name := fileName
	if os.Getenv("LICH_DEV") != "" {
		name = devFileName
	}
	return &Store{path: filepath.Join(dir, name)}
}

// List is the variables of bot id without their values, in name order.
func (s *Store) List(id string) ([]api.BotEnvVar, error) {
	vars, err := s.of(id)
	if err != nil {
		return nil, err
	}
	out := make([]api.BotEnvVar, 0, len(vars))
	for _, v := range vars {
		out = append(out, api.BotEnvVar{Name: v.Name, Description: v.Description})
	}
	return out, nil
}

// Environ is the variables of bot id as environment entries.
func (s *Store) Environ(id string) ([]string, error) {
	vars, err := s.of(id)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(vars))
	for _, v := range vars {
		out = append(out, v.Name+"="+v.Value)
	}
	return out, nil
}

func (s *Store) of(id string) ([]variable, error) {
	if id == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	return all[id], err
}

// Set writes a variable of bot id. An empty value keeps the one it has.
func (s *Store) Set(id, name, description, value string) error {
	if err := validate(name, description, value); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	vars := all[id]
	// Windows reads names ignoring case, so two that differ only in it are one.
	at := slices.IndexFunc(vars, func(v variable) bool { return strings.EqualFold(v.Name, name) })
	switch {
	case at >= 0 && vars[at].Name != name:
		return fmt.Errorf("the bot already has %s, the same name in another case", vars[at].Name)
	case at >= 0:
		vars[at].Description, vars[at].Value = description, cmp.Or(value, vars[at].Value)
	case value == "":
		return errors.New("a new variable needs a value")
	case len(vars) >= api.BotEnvMax:
		return fmt.Errorf("a bot holds at most %d variables: delete one first", api.BotEnvMax)
	default:
		vars = append(vars, variable{Name: name, Description: description, Value: value})
		slices.SortFunc(vars, func(a, b variable) int { return cmp.Compare(a.Name, b.Name) })
	}
	all[id] = vars
	return s.write(all)
}

// Delete removes a variable of bot id; one already gone is not an error.
func (s *Store) Delete(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(all[id]), func(v variable) bool { return v.Name == name })
	if len(kept) == len(all[id]) {
		return nil
	}
	all[id] = kept
	return s.write(all)
}

// Sweep erases the variables of every bot whose env id held does not name, and
// what a write cut short left behind. held is read under the lock: Set follows
// the write of the id it uses, so a bot being given its first is never missed.
func (s *Store) Sweep(held func() ([]string, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut, _ := filepath.Glob(s.path + ".*.tmp") // only a malformed pattern errs
	for _, tmp := range cut {
		if err := os.Remove(tmp); err != nil {
			return fmt.Errorf("remove a partial write of the bots' variables: %w", err)
		}
	}
	all, err := s.read()
	if err != nil || len(all) == 0 {
		return err
	}
	ids, err := held()
	if err != nil {
		return err
	}
	before := len(all)
	for id := range all {
		if !slices.Contains(ids, id) {
			delete(all, id)
		}
	}
	if len(all) == before {
		return nil
	}
	return s.write(all)
}

func (s *Store) read() (map[string][]variable, error) {
	all := map[string][]variable{}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the bots' variables: %w", err)
	}
	// A file holding null decodes to no map at all.
	if json.Unmarshal(raw, &all) != nil || all == nil {
		// Without the decoder's error, which may quote the file.
		return nil, fmt.Errorf("%s does not hold the bots' variables: repair it, or delete it and set them again", s.path)
	}
	return all, nil
}

func (s *Store) write(all map[string][]variable) error {
	for id, vars := range all {
		if len(vars) == 0 {
			delete(all, id)
		}
	}
	if len(all) == 0 {
		if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove the bots' variables: %w", err)
		}
		return nil
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return errors.New("encode the bots' variables")
	}
	return profilestore.WriteFileAtomic(s.path, raw, 0o600)
}

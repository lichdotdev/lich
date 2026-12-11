package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lichdotdev/lich/api"
	exti18n "github.com/lichdotdev/lich/extension/i18n"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

// claudeBinKey is the settings key holding the Claude Code binary path. Claude
// keeps this legacy key (rather than the "provider.<id>.bin" scheme the others
// use) so overrides configured before the providers feature keep resolving.
const claudeBinKey = "claude.bin"

// globalScope is the sentinel project_id for settings that apply to every
// project. A concrete project id scopes the setting to that project only.
const globalScope = ""

// providerDefaultKey holds a provider id in either the global scope or a
// project scope. An absent or empty project value means the project inherits
// the global default dynamically.
const providerDefaultKey = "provider.default"

// GetSetting returns a setting's value for the given scope. An empty opts.ProjectID
// reads the global value. A missing setting returns "" and no error.
func (s *Service) GetSetting(_ context.Context, opts api.GetSettingOptions) (string, error) {
	var value string
	err := s.db.QueryRow(
		`SELECT value FROM settings WHERE key = ? AND project_id = ?`,
		opts.Key, opts.ProjectID,
	).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get setting %q: %w", opts.Key, err)
	}
	return value, nil
}

// SetSetting writes a setting's value for the given scope. An empty opts.ProjectID
// sets the global value.
func (s *Service) SetSetting(_ context.Context, opts api.SetSettingOptions) (api.None, error) {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, project_id, value) VALUES (?, ?, ?)
		 ON CONFLICT(key, project_id) DO UPDATE SET value = excluded.value`,
		opts.Key, opts.ProjectID, opts.Value,
	)
	if err != nil {
		return api.None{}, fmt.Errorf("set setting %q: %w", opts.Key, err)
	}
	return api.None{}, nil
}

// DeleteGlobalSetting removes a global setting, which reads as unset after.
func (s *Service) DeleteGlobalSetting(key string) error {
	if _, err := s.db.Exec(`DELETE FROM settings WHERE key = ? AND project_id = ?`, key, globalScope); err != nil {
		return fmt.Errorf("delete setting %q: %w", key, err)
	}
	return nil
}

// modelKey and effortKey are the settings keys holding the model and effort a
// new chat of this provider starts on, as Settings › Providers names them.
// Their global value is Personal's; a named profile's lives under
// profilePrefKey, since an account on a smaller plan cannot run what a larger
// one does. A project's value of the bare key wins over both. Picking another
// one in a chat moves only that session.
func modelKey(providerID string) string {
	return "provider." + providerID + ".model"
}

func effortKey(providerID string) string {
	return "provider." + providerID + ".effort"
}

// profilePrefKey is key for the profile slug, "" for Personal. The "@" keeps
// a slug off the ".choices" keys that share key's prefix.
func profilePrefKey(key, profile string) string {
	if profile == "" {
		return key
	}
	return key + "@" + profile
}

// ProviderModel is the model a new chat of providerID in projectID, born in
// profile, starts on: the project's value, then the profile's, never another
// profile's. "" for none or on a read failure leaves the provider on its own
// default, as SessionModel's does.
func (s *Service) ProviderModel(providerID, projectID, profile string) string {
	return s.chatPref(modelKey(providerID), projectID, profile)
}

// ProviderEffort is ProviderModel for the reasoning effort.
func (s *Service) ProviderEffort(providerID, projectID, profile string) string {
	return s.chatPref(effortKey(providerID), projectID, profile)
}

func (s *Service) chatPref(key, projectID, profile string) string {
	if projectID != globalScope {
		if value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key, ProjectID: projectID}); err == nil && value != "" {
			return value
		}
	}
	return s.globalSetting(profilePrefKey(key, profile))
}

func (s *Service) globalSetting(key string) string {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key})
	if err != nil {
		return ""
	}
	return value
}

// choicesKey is the settings key holding what the last chat of a provider
// offered for one option category, which Settings › Providers lists as the
// preferences to pick from: no chat open, no other place names them.
func choicesKey(providerID, category string) string {
	return "provider." + providerID + "." + category + ".choices"
}

// SetProviderChoices records the choices a chat of providerID offers for
// category, replacing what an earlier chat offered.
func (s *Service) SetProviderChoices(providerID, category string, choices []api.ChatChoice) error {
	data, err := json.Marshal(choices)
	if err != nil {
		return fmt.Errorf("encode the %s choices of %q: %w", category, providerID, err)
	}
	_, err = s.SetSetting(context.Background(), api.SetSettingOptions{Key: choicesKey(providerID, category), Value: string(data)})
	return err
}

// ProviderEnabled reports whether the user turned providerID on, read the way
// the windows read provider.<id>.enabled: Claude is on unless switched off,
// since it was always offered before providers could be chosen, and every
// other provider is opt-in.
func (s *Service) ProviderEnabled(providerID string) (bool, error) {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: "provider." + providerID + ".enabled"})
	if err != nil {
		return false, err
	}
	switch value {
	case "1":
		return true, nil
	case "0":
		return false, nil
	}
	return providerID == providers.Claude, nil
}

// binKey is the settings key holding a provider's custom binary path. Claude
// uses the legacy "claude.bin"; every other provider is namespaced by id.
func binKey(providerID string) string {
	if providerID == providers.Claude {
		return claudeBinKey
	}
	return "provider." + providerID + ".bin"
}

// binOffKey is the settings key that parks a binary layer: the path stays
// written, but the layer is skipped when resolving. Scoped exactly like the path
// it parks, and on only for the literal "true" — an absent key is a layer nobody
// switched off, which is every layer configured before this key existed.
func binOffKey(providerID string) string {
	return binKey(providerID) + ".off"
}

// ProviderBin resolves a provider's binary path for a project: the project
// override wins, then the global value, then "" (letting the terminal fall back
// to the provider's default). A parked layer is skipped as if it were unset. It
// is the single call the terminal service makes when spawning a session's PTY.
func (s *Service) ProviderBin(providerID, projectID string) string {
	key, offKey := binKey(providerID), binOffKey(providerID)
	if projectID != globalScope && !s.binParked(offKey, projectID) {
		if bin, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key, ProjectID: projectID}); err == nil && bin != "" {
			return bin
		}
	}
	if s.binParked(offKey, globalScope) {
		return ""
	}
	bin, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key, ProjectID: globalScope})
	if err != nil {
		return ""
	}
	return bin
}

// binParked reports a layer switched off in one scope. An unreadable value is
// not one: a layer the user configured keeps resolving rather than silently
// falling through to a different binary.
func (s *Service) binParked(offKey, projectID string) bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: offKey, ProjectID: projectID})
	return err == nil && value == "true"
}

// skipPermissionsKey is the settings key that spawns a provider with its
// permission prompts turned off, in one of two scopes: the project's own
// checkout, and a worktree. Global only, and on only for the literal "true" —
// this hands the agent the machine, so anything else (absent, unreadable, a
// value from some other feature) has to mean no.
//
// Two keys rather than one because a worktree is a throwaway checkout: giving an
// agent free rein there while keeping the prompts in the main working tree is
// the answer most users want, and a single flag cannot express it.
func skipPermissionsKey(providerID string, worktree bool) string {
	key := "provider." + providerID + ".skip-permissions"
	if worktree {
		key += ".worktree"
	}
	return key
}

// SkipPermissions reports whether a session of this provider, starting in cwd,
// runs without its permission prompts. cwd picks the scope: anything but the
// project's own directory is a worktree. A project whose path cannot be read
// falls back to the main-checkout setting — a session lich cannot place is not
// one to answer for with the more permissive of two flags.
func (s *Service) SkipPermissions(providerID, projectID, cwd string) bool {
	root := s.ProjectPath(projectID)
	worktree := root != "" && filepath.Clean(cwd) != filepath.Clean(root)
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: skipPermissionsKey(providerID, worktree), ProjectID: globalScope})
	if err != nil {
		return false
	}
	return value == "true"
}

// ultracodeKey is the settings key that spawns every session of a provider with
// ultracode on. Global only, and on only for the literal "true".
func ultracodeKey(providerID string) string {
	return "provider." + providerID + ".ultracode"
}

// Ultracode reports whether every session of this provider spawns with
// ultracode on.
func (s *Service) Ultracode(providerID string) bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: ultracodeKey(providerID), ProjectID: globalScope})
	return err == nil && value == "true"
}

// pasteUnfoldKey is the settings key that makes a long paste land as the full
// text in a provider that folds it. Global only, and on only for the literal
// "true".
func pasteUnfoldKey(providerID string) string {
	return "provider." + providerID + ".pasteUnfold"
}

// PasteUnfold reports whether a long paste into this provider lands unfolded.
func (s *Service) PasteUnfold(providerID string) bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: pasteUnfoldKey(providerID), ProjectID: globalScope})
	return err == nil && value == "true"
}

// updateChannelKey is the release channel the app update check follows,
// written by Settings › Updates. Global only, and beta only for the literal
// updateChannelBeta: every other value is the stable channel.
const (
	updateChannelKey  = "update.channel"
	updateChannelBeta = "beta"
)

// BetaUpdates reports whether the app update check offers pre-releases.
func (s *Service) BetaUpdates() bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: updateChannelKey, ProjectID: globalScope})
	return err == nil && value == updateChannelBeta
}

// Sandbox rungs, ordered by how much of the machine a session can reach. They
// are the stored spelling of the control in Settings › Providers, and anything
// this list does not name reads as SandboxOff — an unknown value must never be
// the answer that leaves a session unconfined by accident, but it must also
// never confine one the user never asked to confine.
const (
	// SandboxOff runs sessions straight on the machine. The default.
	SandboxOff = "off"
	// SandboxAsk leaves the answer to whoever opens the session — the New
	// worktree dialog and the New session menu both put the question — and
	// confines the session where there is nobody to put it to.
	SandboxAsk = "ask"
	// SandboxWorktrees confines sessions in a worktree and leaves the project's
	// own checkout alone — a worktree is the throwaway one, which is the split
	// skipPermissionsKey already makes for the opposite reason.
	SandboxWorktrees = "worktrees"
	// SandboxEverywhere confines every session of the provider.
	SandboxEverywhere = "everywhere"
)

// sandboxKey is the settings key holding a provider's sandbox rung. Scoped like
// ProviderBin — a project value wins over the global one — because confining is
// a decision about a repository as much as about a provider: the checkout full
// of other people's code is the one to confine, and the user's own scratch
// project is not.
func sandboxKey(providerID string) string {
	return "provider." + providerID + ".sandbox"
}

// SandboxLevel returns the rung configured for a provider in a project: the
// project's own value, then the global one, then SandboxOff. An unreadable or
// unrecognised value is SandboxOff for the reason the constants give.
func (s *Service) SandboxLevel(providerID, projectID string) string {
	switch level := s.projectSetting(sandboxKey(providerID), projectID); level {
	case SandboxAsk, SandboxWorktrees, SandboxEverywhere:
		return level
	}
	return SandboxOff
}

// projectSetting reads one setting the way every sandbox control is scoped: the
// project's own value when it has one, the global value otherwise, and "" when
// neither answers. An unreadable value is indistinguishable from an absent one,
// which is what each caller here wants — every one of them treats the unknown
// state as the restrictive answer.
func (s *Service) projectSetting(key, projectID string) string {
	if projectID != globalScope {
		if value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key, ProjectID: projectID}); err == nil && value != "" {
			return value
		}
	}
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: key, ProjectID: globalScope})
	if err != nil {
		return ""
	}
	return value
}

// The sandbox grant keys each hand a confined session one of the two credentials
// its private home took away, and they are two keys rather than one because they
// open different doors. The agent signs with every identity loaded into it, for
// any host it can reach; the token is one GitHub account's, limited to the scopes
// that account was granted. Someone who wants gh to work does not necessarily
// want to hand over their ssh keys, and the reverse is just as true.
//
// Unlike sandboxKey they carry no provider. A grant describes what exists inside
// the sandbox, not which agent is running in it — and keying them by provider
// would multiply every future grant by the provider list for a distinction
// nobody makes. Which sessions are confined is the rung's question; what a
// confined session may carry in is this one.
//
// Scoped like sandboxKey all the same — a project value wins over the global one
// — because the repository is what the answer is about. On only for the literal
// "true": each puts a credential in front of an agent running unattended, so
// anything else has to mean no.
const (
	sshAgentKey = "sandbox.ssh-agent"
	ghTokenKey  = "sandbox.gh-token"
)

// SandboxSSHAgent reports whether a confined session in this project is given the
// user's ssh agent, which is what makes `git push` work inside one.
func (s *Service) SandboxSSHAgent(projectID string) bool {
	return s.projectSetting(sshAgentKey, projectID) == "true"
}

// SandboxGHToken reports whether a confined session in this project is given a
// GitHub token in its environment, which is what makes gh work inside one: the
// token lives in the system keyring, and a private home cannot reach it.
func (s *Service) SandboxGHToken(projectID string) bool {
	return s.projectSetting(ghTokenKey, projectID) == "true"
}

// SandboxDefault reports whether a session of this provider, starting in cwd,
// is confined unless something says otherwise. cwd picks the scope the same way
// SkipPermissions does: anything but the project's own directory is a worktree,
// and a project whose path cannot be read falls back to the main checkout.
//
// SandboxAsk answers true here, and does so whichever checkout the session
// starts in. It is the rung that hands the decision to whoever opens the
// session, so this function is only reached for it when there was nobody to
// hand it to — an MCP open_session, `lich open`, a respawn of a row nothing
// ever recorded an answer on. The rung exists to confine agents working
// unattended, and a session no human is opening is the unattended case exactly,
// so the answer nobody chose is the confined one.
func (s *Service) SandboxDefault(providerID, projectID, cwd string) bool {
	switch s.SandboxLevel(providerID, projectID) {
	case SandboxEverywhere, SandboxAsk:
		return true
	case SandboxWorktrees:
		root := s.ProjectPath(projectID)
		return root != "" && filepath.Clean(cwd) != filepath.Clean(root)
	}
	return false
}

// ghAccountKey is the settings key holding the gh account a project's GitHub
// calls run as. Project-scoped only, no global fallback: gh already has a
// global answer (its active account), and this exists precisely to override it
// for one repository.
const ghAccountKey = "vcs.account"

// GHAccountForPath returns the gh account login configured for the project the
// checkout at path belongs to, or "" for none. The path is a project directory
// or one of its worktrees — the project services address a checkout by path,
// never by project id, so the mapping is resolved here.
func (s *Service) GHAccountForPath(path string) string {
	projectID := s.projectIDForPath(path)
	if projectID == "" {
		return ""
	}
	login, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: ghAccountKey, ProjectID: projectID})
	if err != nil {
		return ""
	}
	return login
}

// projectIDForPath resolves which project a checkout belongs to: its own
// directory, or a session's (a worktree lives outside the project directory, so
// only its session row ties it back). Returns "" when neither matches.
func (s *Service) projectIDForPath(path string) string {
	if path == "" {
		return ""
	}
	var id string
	err := s.db.QueryRow(
		`SELECT id FROM projects WHERE path = ?
		 UNION ALL
		 SELECT project_id FROM sessions WHERE path = ?
		 LIMIT 1`,
		path, path,
	).Scan(&id)
	if err != nil {
		return ""
	}
	return id
}

// costReadoutKey is the settings key that turns the per-session cost readout
// on. Global only, and off unless it holds "true": the number means nothing on
// a subscription, so it is absent until someone billed per token asks for it.
// A backend setting rather than a UI preference because the flag also gates the
// work — off, no price is ever looked up or fetched, and transcripts are read
// for their tokens alone (TokenLedger).
const costReadoutKey = "usage.cost"

// CostReadout reports whether the session cost readout is on. Any read failure
// answers off, which is the safe default for a number most users must not see.
func (s *Service) CostReadout() bool {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: costReadoutKey, ProjectID: globalScope})
	if err != nil {
		return false
	}
	return value == "true"
}

// promptLanguageKey is the settings key holding the language of the text lich
// types into agent sessions (internal/prompt). Global only. It is independent
// of the UI language, which is the window's preference: people often run the
// interface in one language and talk to their agents in another.
const promptLanguageKey = "prompt.language"

// PromptLanguage is the language lich writes agent prompts in. An absent or
// unknown value, or a failed read, is English, the default every session got
// before the setting existed.
func (s *Service) PromptLanguage() prompt.Lang {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: promptLanguageKey, ProjectID: globalScope})
	if err != nil {
		return prompt.English
	}
	return prompt.Parse(value)
}

// interfaceLanguageKey is the window's own setting for the language it shows
// (native/cmd/lich-native uiLanguageKey); empty follows the system's.
const interfaceLanguageKey = "lich.appearance.language"

// InterfaceLanguage is the tag of the language the window shows, resolved the
// window's way as far as the backend can: the stored choice, or before one is
// made the environment's locale. macOS and Windows keep the system's language
// outside the environment, so there an unset choice reads English until a
// window attaches and says otherwise. A failed read is English too.
func (s *Service) InterfaceLanguage() string {
	value, err := s.GetSetting(context.Background(), api.GetSettingOptions{Key: interfaceLanguageKey, ProjectID: globalScope})
	if err != nil {
		return string(prompt.English)
	}
	if value == "" {
		value = exti18n.TagFromEnv(os.Getenv)
	}
	tags := make([]string, len(prompt.Langs))
	for i, l := range prompt.Langs {
		tags[i] = string(l)
	}
	return cmp.Or(exti18n.Match(value, tags), string(prompt.English))
}

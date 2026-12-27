package api

var (
	BotsList          = define[None, []Bot]("bots.List")
	BotsSetRole       = define[SetBotRoleOptions, None]("bots.SetRole")
	BotsSaveRoutine   = define[SaveRoutineOptions, Routine]("bots.SaveRoutine")
	BotsDeleteRoutine = define[RoutineIDOptions, None]("bots.DeleteRoutine")
	// BotsSwitchRoutine is the window's alone: no agent tool turns back on a
	// routine the person turned off.
	BotsSwitchRoutine = define[SwitchRoutineOptions, None]("bots.SwitchRoutine")
	BotsRunNow        = define[RoutineIDOptions, None]("bots.RunNow")
	BotsRuns          = define[BotRunsOptions, []RoutineRun]("bots.Runs")
	BotsResume        = define[SessionIDOptions, None]("bots.Resume")
	BotsSetLimit      = define[SetBotLimitOptions, None]("bots.SetLimit")
	BotsSetSpendLimit = define[SetBotSpendLimitOptions, None]("bots.SetSpendLimit")
	BotsSetLook       = define[SetBotLookOptions, None]("bots.SetLook")
	BotsFiles         = define[SessionIDOptions, BotFiles]("bots.Files")
	BotsSetMCP        = define[SetBotMCPOptions, None]("bots.SetMCP")
	// The variables of a bot are the window's alone: no agent tool sets one, and
	// no answer carries a value.
	BotsEnv        = define[SessionIDOptions, BotEnv]("bots.Env")
	BotsSetEnv     = define[SetBotEnvOptions, None]("bots.SetEnv")
	BotsDeleteEnv  = define[BotEnvNameOptions, None]("bots.DeleteEnv")
	BotsSetRuntime = define[SetBotRuntimeOptions, None]("bots.SetRuntime")
	BotsHandOver   = define[SessionIDOptions, None]("bots.HandOver")
	// BotsSetGit is the window's alone: no agent tool turns a bot's own
	// switches back on.
	BotsSetGit         = define[SetBotGitOptions, None]("bots.SetGit")
	BotsMemoryDiff     = define[SessionIDOptions, BotMemoryDiff]("bots.MemoryDiff")
	BotsMarkMemorySeen = define[MarkBotMemorySeenOptions, None]("bots.MarkMemorySeen")

	// The agent's own side: each acts on the session named by From, the one
	// the calling agent runs in, never on another.
	BotsQuiet            = define[FromOptions, None]("bots.Quiet")
	BotsSetOwnRole       = define[SetOwnRoleOptions, None]("bots.SetOwnRole")
	BotsOwnRoutines      = define[FromOptions, []Routine]("bots.OwnRoutines")
	BotsSaveOwnRoutine   = define[SaveOwnRoutineOptions, Routine]("bots.SaveOwnRoutine")
	BotsDeleteOwnRoutine = define[OwnRoutineIDOptions, None]("bots.DeleteOwnRoutine")
	BotsCreateOwn        = define[CreateBotOptions, CreatedBot]("bots.CreateOwn")
)

// The outcomes a routine run ends in. A run is RunRunning from the moment its
// prompt is handed to the session until that turn ends, and RunWaiting while
// that turn is stopped on the person.
const (
	RunRunning  = "running"
	RunQuiet    = "quiet"
	RunReported = "reported"
	RunFailed   = "failed"
	RunSkipped  = "skipped"
	RunWaiting  = "waiting"
	RunStopped  = "stopped"
)

// Why a bot's routines are paused.
const (
	PausedLimit    = "limit"
	PausedFailures = "failures"
	// PausedSpend: the day's BotSpend.Limit, in BotSpend.LimitUnit.
	PausedSpend = "spend"
)

// The units a bot's daily spend is counted and limited in.
const (
	SpendTokens = "tokens"
	SpendUSD    = "usd"
)

// Why no spend limit holds a bot (BotSpend.Off).
const (
	// SpendOffCostHidden: its provider records only a cost, and the cost
	// readout (usage.cost) is off.
	SpendOffCostHidden = "cost-hidden"
	// SpendOffNotRecorded: its provider records neither tokens nor a cost.
	SpendOffNotRecorded = "not-recorded"
	// SpendOffUnitChanged: Limit was set in LimitUnit, which its sessions no
	// longer record.
	SpendOffUnitChanged = "unit-changed"
	// SpendOffResumed: the person resumed it past the limit, until midnight.
	SpendOffResumed = "resumed"
)

// BotSpend is what a bot spent today, every session that works for it
// included, and the limit on it. Unit is what Used is in and a new limit must
// be set in, "" when nothing its sessions record can be limited. Limit is the
// saved one, 0 for none, in LimitUnit. Off is why no limit can hold or the
// saved one does not, "" when it does or there is none to hold.
type BotSpend struct {
	Unit      string  `json:"unit"`
	Used      float64 `json:"used"`
	Limit     float64 `json:"limit"`
	LimitUnit string  `json:"limitUnit"`
	Off       string  `json:"off"`
}

// QuietMarker is the final message a routine's turn ends with to stay quiet,
// for the agents lich's MCP tools do not reach.
const QuietMarker = "[[quiet]]"

// Bot is a session with a role: a session lich wakes on its routines.
// PausedUntil is unix seconds, 0 for a bot whose routines run.
type Bot struct {
	SessionID string `json:"sessionId"`
	// Label and ProjectID are the bot's session's: a bot is listed while that
	// session is closed too.
	Label        string `json:"label"`
	ProjectID    string `json:"projectId"`
	Role         string `json:"role"`
	DailyLimit   int    `json:"dailyLimit"`
	PausedUntil  int64  `json:"pausedUntil"`
	PausedReason string `json:"pausedReason"`
	// Spend is the day's tokens or dollars, beside DailyLimit's runs.
	Spend    BotSpend `json:"spend"`
	Failures int      `json:"failures"`
	// Look is the character the bot is drawn as, one of Looks.
	Look string `json:"look"`
	// Home is the bot's own directory, its instructions, memory, channel
	// notes and skills: it outlives the session and its role.
	Home string `json:"home"`
	// Former is the session the bot ran in before its provider or profile
	// last changed, "" for none: that chat stays open as a plain one.
	Former   string    `json:"former"`
	Routines []Routine `json:"routines"`
	// Running is the routine run in flight, "" for none; RunState its state.
	Running  string `json:"running"`
	RunState string `json:"runState"`
	// Git is what the bot's sessions may run, and GitUnheld the sessions of it
	// where lich cannot hold a switch that is off (docs/hooks/bot-access.md).
	Git       BotGit         `json:"git"`
	GitUnheld []BotGitUnheld `json:"gitUnheld"`
	// LastAt is when a turn of the bot, or of one of its channel seats or
	// routine sessions, last started or ended, else when it became a bot, in
	// unix seconds.
	LastAt int64 `json:"lastAt"`
}

// The git actions a bot is switched for, as BotGit and the /bot-access
// answer name them.
const (
	GitPush  = "push"
	GitTag   = "tag"
	GitMerge = "merge"
)

// BotGit is which git actions a bot's sessions may run: pushing branches,
// pushing tags (and creating releases) and merging pull requests.
type BotGit struct {
	Push  bool `json:"push"`
	Tag   bool `json:"tag"`
	Merge bool `json:"merge"`
}

// Why a session of a bot does not hold its git switches.
const (
	// GitUnheldOldPlugin: its hooks come from a lich-plugin release older
	// than the /bot-access hook.
	GitUnheldOldPlugin = "old-plugin"
	// GitUnheldNoHooks: its provider runs no hook there (Cursor CLI's chat).
	GitUnheldNoHooks = "no-hooks"
)

// BotGitUnheld is a session working for a bot where a git switch turned off
// is not enforced, and why.
type BotGitUnheld struct {
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason"`
}

// SetBotGitOptions sets which git actions bot SessionID's sessions may run,
// from their next tool call.
type SetBotGitOptions struct {
	SessionID string `json:"sessionId"`
	Git       BotGit `json:"git"`
}

// BotMemoryDiff is what a bot's notes and skills changed since the person last
// opened each, one entry per file that differs.
type BotMemoryDiff struct {
	Files []BotFileDiff `json:"files"`
}

// The ways a bot's file can differ from the copy the person last opened.
const (
	BotFileAdded   = "added"
	BotFileChanged = "changed"
	BotFileRemoved = "removed"
)

// BotFileDiff is one file of a bot's home against the copy the person last
// opened: Path relative to the home, slash-separated, the lines added and
// removed, and the unified diff itself.
type BotFileDiff struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Diff    string `json:"diff"`
}

// MarkBotMemorySeenOptions records that the person opened Path, relative to bot
// SessionID's home: its diff starts again from what it holds now.
type MarkBotMemorySeenOptions struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
}

// BotMoved is a bot that ran in session From and runs in To.
type BotMoved struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// BotMemoryChanged is a bot whose files' diff changed: Changed are the paths
// that now differ from what the person last opened.
type BotMemoryChanged struct {
	SessionID string   `json:"sessionId"`
	Changed   []string `json:"changed"`
}

// BotAccessRequest is a /bot-access call (docs/hooks/bot-access.md): a shell
// command or an MCP tool a session is about to run.
type BotAccessRequest struct {
	SessionID         string `json:"session_id"`
	ProviderSessionID string `json:"provider_session_id"`
	Tool              string `json:"tool"`
	Command           string `json:"command"`
	MCPTool           string `json:"mcp_tool"`
	Cwd               string `json:"cwd"`
}

// The decisions a BotAccessAnswer carries.
const (
	BotAccessAllow = "allow"
	BotAccessDeny  = "deny"
)

// BotAccessAnswer is lich's decision on a BotAccessRequest. Locked is whether
// the session works for a bot with a git switch off, which the client keeps,
// with OfflineReason, for when lich does not answer.
type BotAccessAnswer struct {
	Decision      string `json:"decision"`
	Reason        string `json:"reason,omitempty"`
	Locked        bool   `json:"locked"`
	OfflineReason string `json:"offline_reason,omitempty"`
}

// BotFiles is what a bot's home holds: its notes, and its skills; and the
// library's MCP servers, each switched for this bot.
type BotFiles struct {
	// Home is the bot's home folder, which a BotFileDiff's Path is relative to.
	Home   string         `json:"home"`
	Files  []Artifact     `json:"files"`
	Skills []BotSkill     `json:"skills"`
	MCP    []BotMCPServer `json:"mcp"`
	// MCPChatOnly is whether the bot's provider takes MCP servers per session
	// only in its chat: a terminal of it gets none of the bot's.
	MCPChatOnly bool `json:"mcpChatOnly"`
	// MCPNone is whether the bot's provider takes none of them on this
	// system: Crush on Windows.
	MCPNone bool `json:"mcpNone"`
}

// BotMCPServer is one of the library's MCP servers as a bot has it: On when
// the bot switched it on, Everywhere when Settings already hands it to every
// session of the bot's provider and profile, which the bot cannot undo.
type BotMCPServer struct {
	Name       string `json:"name"`
	Command    string `json:"command"`
	On         bool   `json:"on"`
	Everywhere bool   `json:"everywhere"`
}

// BotSkill is a skill a bot keeps, read from its SKILL.md's front matter.
type BotSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

// Routine is a prompt typed at a bot again and again: every Every minutes, or
// at Clock (HH:MM) on Days (0 is Sunday; empty is every day). ActiveFrom and
// ActiveTo (HH:MM, both or neither) bound when an interval may run and mean
// nothing to a clock time. Check is a command run first: exit 0 wakes the agent with its output, 1 skips quietly, anything
// else is a failure. By is "" for the person, ScheduledByAgent for the bot.
type Routine struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"`
	Name       string `json:"name"`
	Every      int    `json:"every"`
	Clock      string `json:"clock"`
	Days       []int  `json:"days"`
	ActiveFrom string `json:"activeFrom"`
	ActiveTo   string `json:"activeTo"`
	Prompt     string `json:"prompt"`
	Check      string `json:"check"`
	By         string `json:"by"`
	// Off is a routine the person switched off (BotsSwitchRoutine): it runs only
	// on BotsRunNow. Saving a routine leaves it as it is.
	Off bool `json:"off"`
	// Event is what wakes an event routine, one of RoutineEvents, "" for a
	// schedule. An event routine looks every Every minutes and wakes the bot
	// only on something it has not seen; Filter narrows what counts.
	Event  string        `json:"event"`
	Filter RoutineFilter `json:"filter"`
	// Model and Effort, either set, run the routine in a session of its own
	// born on them (Seat, once opened), with the bot's home; both "" run it in
	// the bot's own session.
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Seat   string `json:"seat"`
	// Next is when it runs next, unix seconds, 0 when it cannot.
	Next int64 `json:"next"`
}

// The events an event routine wakes on.
const (
	EventPROpened        = "pr_opened"
	EventReviewRequested = "review_requested"
	EventChecksFailed    = "checks_failed"
	EventPRComment       = "pr_comment"
	EventIssueOpened     = "issue_opened"
	EventPRMerged        = "pr_merged"
	EventMyPRReviewed    = "my_pr_reviewed"
	EventRunFinished     = "run_finished"
)

// RoutineEvents is every event, in the order the window lists them.
var RoutineEvents = []string{EventPROpened, EventReviewRequested, EventChecksFailed, EventPRComment,
	EventMyPRReviewed, EventPRMerged, EventIssueOpened, EventRunFinished}

// EventEveryDefault is the interval, in minutes, a new event routine
// suggests; the person picks their own.
const EventEveryDefault = 2

// EventEveryMin is the shortest interval an event routine looks on, in
// minutes. Each look is a call against GitHub's API limit of 5,000 requests
// an hour per account; one a minute per routine leaves room for dozens.
const EventEveryMin = 1

// RoutineFilter narrows an event routine. Base and Label match exactly, ""
// for any: on a pull request its target branch and a label, on a finished run
// the run's own branch (a tag run's tag) and its workflow's name or file.
// Base may be BranchDefault instead of a name. Drafts lets a draft pull request
// wake it. Writers keeps what somebody without write access to the repository
// wrote from waking it, and Failed, on a finished run, every run that did not fail.
type RoutineFilter struct {
	Base    string `json:"base"`
	Label   string `json:"label"`
	Drafts  bool   `json:"drafts"`
	Writers bool   `json:"writers"`
	Failed  bool   `json:"failed"`
}

// BranchDefault is a RoutineFilter's Base meaning the repository's default
// branch, whatever its name. git refuses a colon in a branch or tag name
// (git-check-ref-format), so it is never one's own.
const BranchDefault = ":default"

// WritersByDefault is whether a new routine on event starts with
// RoutineFilter.Writers: strangers opening something is what the two events
// left out are for.
func WritersByDefault(event string) bool {
	return event != "" && event != EventPROpened && event != EventIssueOpened
}

// ForgeNews is one thing an event routine found on the forge. Key tells it
// apart from every other: a pull request's number, or the number with the
// head, check, comment or review it is about, or a run's id. Detail is that
// check, comment, review or run in a line.
type ForgeNews struct {
	Key    string   `json:"key"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	Author string   `json:"author"`
	Base   string   `json:"base"`
	Labels []string `json:"labels"`
	Draft  bool     `json:"draft"`
	Detail string   `json:"detail"`
	// Conclusion is how a finished run ended, as its forge spells it, and
	// HeadBranch and HeadSHA what it ran on (a tag run's branch is the tag);
	// "" for anything but a run.
	Conclusion string `json:"conclusion"`
	HeadBranch string `json:"headBranch"`
	HeadSHA    string `json:"headSha"`
	// Starter is who a run answers to: who started it, or the owner of the fork
	// its code comes from. "" for anything but a run and where the forge does not
	// say. Fork is whether HeadBranch is a fork's.
	Starter string `json:"starter"`
	Fork    bool   `json:"fork"`
}

// RoutineRun is one time a routine came due.
type RoutineRun struct {
	ID          int64  `json:"id"`
	RoutineID   string `json:"routineId"`
	RoutineName string `json:"routineName"`
	SessionID   string `json:"sessionId"`
	Started     int64  `json:"started"`
	Ended       int64  `json:"ended"`
	Outcome     string `json:"outcome"`
	Summary     string `json:"summary"`
	// Chat is the session the run was delivered to; Model and Effort what it
	// ran on, "" for the provider's default.
	Chat   string `json:"chat"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

// SetBotRuntimeOptions sets what a bot runs on. On the Kind and Profile it
// already has, Model and Effort change in its own session, "" leaving one as it
// is. Another Kind or Profile moves it to a new session born on the four, ""
// for the bot's own on the same Kind and the provider's default on another; the
// session it ran in stays open.
type SetBotRuntimeOptions struct {
	SessionID string `json:"sessionId"`
	Kind      string `json:"kind"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	Profile   string `json:"profile"`
}

// SetBotRoleOptions makes a session a bot with Role, or, with Role empty, a
// plain session again.
type SetBotRoleOptions struct {
	SessionID string `json:"sessionId"`
	Role      string `json:"role"`
}

// SaveRoutineOptions writes a routine: a new one when ID is "".
type SaveRoutineOptions struct {
	Routine Routine `json:"routine"`
}

// RoutineIDOptions names a routine.
type RoutineIDOptions struct {
	ID string `json:"id"`
}

// SwitchRoutineOptions turns routine ID on or off.
type SwitchRoutineOptions struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

// BotRunsOptions pages a bot's history, newest first.
type BotRunsOptions struct {
	SessionID string `json:"sessionId"`
	Limit     int    `json:"limit"`
}

// SetBotLimitOptions caps the routine runs a bot starts per day.
// Looks are the characters a bot can be drawn as, in the order a new bot is
// given the first one its project has not used yet.
var Looks = []string{"king", "smith", "mage", "scout", "rogue", "cleric", "bard", "druid"}

type SetBotLookOptions struct {
	SessionID string `json:"sessionId"`
	Look      string `json:"look"`
}

// SetBotMCPOptions switches the library's MCP server Name on or off for bot
// SessionID's sessions born from now on.
type SetBotMCPOptions struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	On        bool   `json:"on"`
}

// What a bot's variables may measure. A notice names every one of them, so
// their number, names and descriptions are kept to a few kilobytes a wake.
const (
	BotEnvMax            = 20
	BotEnvNameMax        = 64
	BotEnvDescriptionMax = 160
	// BotEnvValueMax, in bytes, holds a PEM key or a long JWT. The systems'
	// ceilings are above it: 32,767 characters a variable on Windows
	// (SetEnvironmentVariable), 128 KiB on Linux (MAX_ARG_STRLEN), and 1 MiB for
	// the whole environment with the arguments on macOS (ARG_MAX).
	BotEnvValueMax = 8 << 10
)

// BotEnvVar is an environment variable of a bot as anybody but its agent sees
// it: never its value, nor any part of it.
type BotEnvVar struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// BotEnv is the variables of bot SessionID, in name order.
type BotEnv struct {
	SessionID string      `json:"sessionId"`
	Vars      []BotEnvVar `json:"vars"`
	// Pending is whether a session of the bot runs without the variables as
	// they now stand, which it gets at its next start.
	Pending bool `json:"pending"`
}

// SetBotEnvOptions writes variable Name of bot SessionID, for its sessions born
// from now on. Description is written as given; an empty Value keeps the one the
// variable has, and is refused for a new one.
type SetBotEnvOptions struct {
	SessionID   string `json:"sessionId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       string `json:"value"`
}

// BotEnvNameOptions names a variable of bot SessionID.
type BotEnvNameOptions struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
}

type SetBotLimitOptions struct {
	SessionID  string `json:"sessionId"`
	DailyLimit int    `json:"dailyLimit"`
}

// SetBotSpendLimitOptions caps what a bot spends per day, in the unit its
// BotSpend.Unit names; a Limit of 0 turns the cap off.
type SetBotSpendLimitOptions struct {
	SessionID string  `json:"sessionId"`
	Limit     float64 `json:"limit"`
	Unit      string  `json:"unit"`
}

// FromOptions names the calling agent's session.
type FromOptions struct {
	From string `json:"from"`
}

// CreateBotOptions opens a new bot in the project of the session From. Kind,
// Model and Effort default to From's; Look to the one the project uses least;
// Instructions, when given, are the text of the bot's INSTRUCTIONS.md.
type CreateBotOptions struct {
	From         string `json:"from"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	Look         string `json:"look"`
	Kind         string `json:"kind"`
	Model        string `json:"model"`
	Effort       string `json:"effort"`
	Instructions string `json:"instructions"`
}

// CreatedBot is the session a new bot runs in.
type CreatedBot struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SetOwnRoleOptions is SetBotRoleOptions for the agent's own session.
type SetOwnRoleOptions struct {
	From string `json:"from"`
	Role string `json:"role"`
}

// SaveOwnRoutineOptions is SaveRoutineOptions for the agent's own session.
type SaveOwnRoutineOptions struct {
	From    string  `json:"from"`
	Routine Routine `json:"routine"`
	// Writers and Failed are Routine.Filter's, read here alone: nil leaves an
	// existing routine's as it is, so an edit that does not name them never
	// widens who wakes the bot, and gives a new one its default.
	Writers *bool `json:"writers,omitempty"`
	Failed  *bool `json:"failed,omitempty"`
}

// OwnRoutineIDOptions names one of the agent's own routines.
type OwnRoutineIDOptions struct {
	From string `json:"from"`
	ID   string `json:"id"`
}

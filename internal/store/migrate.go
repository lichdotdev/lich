package store

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// migrations take a database from one schema version to the next: a database
// whose PRAGMA user_version is n has had migrations[:n] applied, so the number of
// entries is the version this binary writes. Append only. The index is all a
// database on disk remembers of a migration, so an entry that shipped is never
// edited, reordered or removed, and `schema` stays the version-1 shape: a column
// added later is an ALTER here, not a line there.
var migrations = []func(*sql.Tx) error{
	legacyMigrations,
	addSessionEffort,
	addSessionFolder,
	addSessionUltracode,
	addSessionSubagent,
	addCostReported,
	addSessionColor,
	addProviderSessionTombstones,
	addSessionProfile,
	addSessionForked,
	addProjectServices,
	addThreadFixes,
	addSessionWatch,
	addSessionFilesID,
	markLichContinuations,
	addCostResponses,
	markThreadFixCommits,
	addSessionView,
	addSessionChatMode,
	addViewedFiles,
	addSessionPullRequests,
	addSessionBrought,
	addServers,
	addServerSeen,
	addBots,
	addBotMCP,
	addChannelFiles,
	orderChannelMembers,
	addSessionLean,
	addUsageLedger,
	addUsageHistory,
	addSessionTurn,
	dropMembersNoBot,
	addBotGit,
	addSessionGitKept,
	addBotSpendLimit,
	addRoutineOff,
	ownNoClockRuns,
	addSidebarActivity,
	addBotEnvID,
	addChannelReplyTo,
	addChannelChanges,
	addChannelWaits,
	addChannelDeliveries,
	addRoutineWho,
}

// addRoutineWho is version 45: whose news wakes an event routine, and whether
// only a failed run does (api.RoutineFilter). Every routine there was keeps
// waking on what it did.
func addRoutineWho(tx *sql.Tx) error {
	for _, column := range []string{"filter_writers", "filter_failed"} {
		if _, err := tx.Exec(`ALTER TABLE routines ADD COLUMN ` + column + ` INTEGER NOT NULL DEFAULT 0`); err != nil && !migrationApplied(err) {
			return err
		}
	}
	return nil
}

// addChannelDeliveries is version 44: the pull requests a channel keeps of the
// sessions its members opened (deliveries.go). Old merges are not brought in.
func addChannelDeliveries(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS channel_deliveries (
    channel_id    TEXT    NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    url           TEXT    NOT NULL,
    forge         TEXT    NOT NULL,
    number        INTEGER NOT NULL,
    title         TEXT    NOT NULL,
    base          TEXT    NOT NULL,
    here          INTEGER NOT NULL,
    member_id     TEXT    NOT NULL,
    member_label  TEXT    NOT NULL,
    session_id    TEXT    NOT NULL,
    session_title TEXT    NOT NULL,
    merged_at     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (channel_id, url)
) WITHOUT ROWID`)
	return err
}

// addChannelWaits is version 43: what each member's last post in a channel
// left it waiting on, so a restart keeps it (internal/bots channelWait).
func addChannelWaits(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS channel_waits (
    channel_id TEXT    NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    member     TEXT    NOT NULL,
    waiting_on TEXT    NOT NULL,
    post_id    INTEGER NOT NULL,
    since      INTEGER NOT NULL,
    chased     INTEGER NOT NULL,
    root       INTEGER NOT NULL,
    left_name  TEXT    NOT NULL,
    PRIMARY KEY (channel_id, member)
) WITHOUT ROWID`)
	return err
}

// addChannelChanges is version 42: the files the turn of a worked line changed.
// Lines written before it have none.
func addChannelChanges(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS channel_changes (
    message_id INTEGER NOT NULL REFERENCES channel_messages(id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    path       TEXT    NOT NULL,
    added      INTEGER NOT NULL,
    removed    INTEGER NOT NULL,
    diffs      TEXT    NOT NULL,
    unplaced   INTEGER NOT NULL,
    cut        INTEGER NOT NULL,
    PRIMARY KEY (message_id, position)
) WITHOUT ROWID`)
	return err
}

// addChannelReplyTo is version 41: the id of the message a channel line
// answers, 0 for the rows already there and every line that answers none.
func addChannelReplyTo(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE channel_messages ADD COLUMN reply_to INTEGER NOT NULL DEFAULT 0`)
	if err != nil && migrationApplied(err) {
		return nil
	}
	return err
}

// addBotEnvID is version 40: the name a bot's environment variables are kept
// under outside the database (internal/botenv), ” for a bot that never had one.
func addBotEnvID(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE bots ADD COLUMN env_id TEXT NOT NULL DEFAULT ''`)
	if err != nil && migrationApplied(err) {
		return nil
	}
	return err
}

// addSidebarActivity is version 39: when a bot was last active and when a
// channel was made, what the sidebar's Bots list is ordered by. Zero for the
// rows already there.
func addSidebarActivity(tx *sql.Tx) error {
	for _, stmt := range []string{
		`ALTER TABLE bots ADD COLUMN active_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE channels ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := tx.Exec(stmt); err != nil && !migrationApplied(err) {
			return err
		}
	}
	return nil
}

// ownNoClockRuns is version 38: active hours stopped bounding a clock time, so
// one outside them, which never ran, has its occurrences counted from now.
// Without it the scheduler would take the last as missed and run it at once.
func ownNoClockRuns(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE routines SET last_due = unixepoch()
		WHERE clock != '' AND active_from != '' AND (clock < active_from OR clock >= active_to)`)
	return err
}

// addRoutineOff is version 37: whether the person switched a routine off
// (SwitchRoutine). Every routine there was stays on.
func addRoutineOff(tx *sql.Tx) error {
	if _, err := tx.Exec(`ALTER TABLE routines ADD COLUMN off INTEGER NOT NULL DEFAULT 0`); err != nil && !migrationApplied(err) {
		return err
	}
	return nil
}

// addBotGit is version 34: the git actions a bot's sessions may not run, as a
// JSON array of api.GitPush, api.GitTag and api.GitMerge (SetBotGit), ” for
// none; and on a session, the bot whose switches it answers to because an
// agent of that bot opened it, resolved once at its spawn (SetSessionGitBot).
func addBotGit(tx *sql.Tx) error {
	for _, stmt := range []string{
		`ALTER TABLE bots ADD COLUMN git_off TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE sessions ADD COLUMN git_bot TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := tx.Exec(stmt); err != nil && !migrationApplied(err) {
			return err
		}
	}
	return nil
}

// addSessionGitKept is version 35: the git actions a session that was a bot
// may still not run, kept when its agent removed its role (KeepBotGit), as
// bots.git_off holds them.
func addSessionGitKept(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN git_kept TEXT NOT NULL DEFAULT ''`)
	if err != nil && migrationApplied(err) {
		return nil
	}
	return err
}

// dropMembersNoBot takes out of every channel the members that are no bot, from
// before a channel held bots only, and parks the seats they held, which would
// otherwise turn into cards of the sidebar. A project showing one of them shows
// its member instead, or the first session open with a card, which a bot's seat
// or a routine's session is not. The threads stay.
func dropMembersNoBot(tx *sql.Tx) error {
	_, err := tx.Exec(`
UPDATE sessions SET is_open = 0, closed_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE is_open = 1 AND id IN (
    SELECT seat FROM channel_members WHERE seat != '' AND session_id NOT IN (SELECT session_id FROM bots));
UPDATE projects SET active_session_id = COALESCE(
    (SELECT s.id FROM channel_members cm JOIN sessions s ON s.id = cm.session_id WHERE cm.seat = active_session_id AND s.is_open = 1),
    (SELECT id FROM sessions WHERE project_id = projects.id AND is_open = 1 AND lean = 0 ORDER BY position LIMIT 1), '')
WHERE active_session_id IN (
    SELECT seat FROM channel_members WHERE seat != '' AND session_id NOT IN (SELECT session_id FROM bots));
DELETE FROM channel_members WHERE session_id NOT IN (SELECT session_id FROM bots);`)
	return err
}

// addSessionTurn is version 32: where a session's turn stands, ” with none
// open, 'open' while one runs, 'cut' once lich ended under it (turns.go). A
// row already holding the column keeps what it says, as the steps beside it
// leave a table they find.
func addSessionTurn(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN turn TEXT NOT NULL DEFAULT ''`)
	if err != nil && migrationApplied(err) {
		return nil
	}
	return err
}

// addUsageHistory is version 31: the conversations that ran before the daily
// usage ledger, and what a conversation counted again after its reported figure
// has filed already: its cost whole, its tokens per transcript (recount.go).
// Every conversation a session holds or held is marked, stale when the cost
// readout is off, as it was while nothing was counted.
func addUsageHistory(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS usage_untracked (
    conversation TEXT    NOT NULL PRIMARY KEY,
    stale        INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS usage_covered (
    session_id         TEXT    NOT NULL,
    transcript_id      TEXT    NOT NULL,
    input_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens      INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    untracked          INTEGER NOT NULL,
    PRIMARY KEY (session_id, transcript_id)
);
CREATE TABLE IF NOT EXISTS usage_recount (
    session_id   TEXT    NOT NULL,
    conversation TEXT    NOT NULL,
    cost_usd     REAL    NOT NULL,
    kept_usd     REAL    NOT NULL,
    closed       INTEGER NOT NULL,
    PRIMARY KEY (session_id, conversation)
);
INSERT OR IGNORE INTO usage_untracked (conversation, stale)
SELECT conversation, NOT EXISTS (SELECT 1 FROM settings WHERE key = 'usage.cost' AND project_id = '' AND value = 'true') FROM (
SELECT provider_session_id AS conversation FROM sessions WHERE provider_session_id <> ''
UNION SELECT provider_session_id FROM provider_session_tombstones
UNION SELECT transcript_id FROM session_costs WHERE instr(transcript_id, '/') = 0 AND instr(transcript_id, '#') = 0);`)
	return err
}

// addUsageLedger is version 30: the running tokens of each cost ledger and
// whether its cost covers them (Ledger.Unpriced), every row already there marked
// as counted before tokens were (ResetCostLedger), what a fork has still to
// take off its own counts (SaveForkCostOffset), the cost a save could not file
// on the day of its tokens (owed.go), and the
// daily usage ledger (usage.go), which has no foreign key so a deleted session's
// spend stays in it. What was spent before it existed is filed whole under the
// day its session last counted a turn, as CostTotals dated it, with no tokens
// and no model; hands-on time under the day the session closed, or today.
func addUsageLedger(tx *sql.Tx) error {
	_, err := tx.Exec(`
ALTER TABLE session_costs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_costs ADD COLUMN output_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_costs ADD COLUMN cache_read_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_costs ADD COLUMN cache_write_tokens INTEGER NOT NULL DEFAULT 0;
ALTER TABLE session_costs ADD COLUMN priced INTEGER NOT NULL DEFAULT 1;
ALTER TABLE session_costs ADD COLUMN tokens_untracked INTEGER NOT NULL DEFAULT 0;
UPDATE session_costs SET tokens_untracked = 1;
CREATE TABLE usage_owed (
    session_id         TEXT    NOT NULL,
    transcript_id      TEXT    NOT NULL,
    day                TEXT    NOT NULL,
    provider           TEXT    NOT NULL,
    model              TEXT    NOT NULL,
    known              INTEGER NOT NULL,
    cost_usd           REAL    NOT NULL DEFAULT 0,
    input_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens      INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, transcript_id, day, provider, model, known)
);
CREATE TABLE usage_fork_pending (
    session_id         TEXT    NOT NULL PRIMARY KEY,
    cost_usd           REAL    NOT NULL,
    input_tokens       INTEGER NOT NULL,
    output_tokens      INTEGER NOT NULL,
    cache_read_tokens  INTEGER NOT NULL,
    cache_write_tokens INTEGER NOT NULL,
    cost_known         INTEGER NOT NULL DEFAULT 1,
    history_input_tokens       INTEGER NOT NULL DEFAULT 0,
    history_output_tokens      INTEGER NOT NULL DEFAULT 0,
    history_cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    history_cache_write_tokens INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE usage_daily (
    day                TEXT    NOT NULL,
    session_id         TEXT    NOT NULL,
    provider           TEXT    NOT NULL,
    model              TEXT    NOT NULL,
    project_id         TEXT    NOT NULL,
    project_name       TEXT    NOT NULL,
    bot_id             TEXT    NOT NULL,
    bot_name           TEXT    NOT NULL,
    cost_usd           REAL    NOT NULL DEFAULT 0,
    input_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens      INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    hands_on_seconds   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (day, session_id, provider, model)
);
INSERT INTO usage_daily (day, session_id, provider, model, project_id, project_name, bot_id, bot_name, cost_usd)
SELECT date(c.seen, 'unixepoch', 'localtime'), s.id, s.kind, '', s.project_id, p.name,
       COALESCE(bot.id, ''), COALESCE(bot.label, ''), MAX(c.cost - s.fork_cost_offset, 0)
  FROM (SELECT session_id, SUM(cost_usd) AS cost, MAX(updated_at) AS seen
          FROM session_costs GROUP BY session_id) c
  JOIN sessions s ON s.id = c.session_id
  JOIN projects p ON p.id = s.project_id
  LEFT JOIN (SELECT id, label FROM sessions) bot ON bot.id = ` + usageBotOf + `
 WHERE c.seen > 0;
INSERT INTO usage_daily (day, session_id, provider, model, project_id, project_name, bot_id, bot_name, hands_on_seconds)
SELECT date(CASE WHEN s.closed_at > 0 THEN s.closed_at ELSE CAST(strftime('%s', 'now') AS INTEGER) END,
            'unixepoch', 'localtime'),
       s.id, s.kind, '', s.project_id, p.name, COALESCE(bot.id, ''), COALESCE(bot.label, ''), h.seconds
  FROM session_hands_on h
  JOIN sessions s ON s.id = h.session_id
  JOIN projects p ON p.id = s.project_id
  LEFT JOIN (SELECT id, label FROM sessions) bot ON bot.id = ` + usageBotOf + `
 WHERE true
ON CONFLICT(day, session_id, provider, model) DO UPDATE SET hands_on_seconds = excluded.hands_on_seconds;
CREATE INDEX usage_daily_day ON usage_daily (day);`)
	return err
}

// orderChannelMembers is the order a channel's members answer the person in,
// its first one replacing first_member: every channel keeps the order the
// window showed, its first member first, then the rest by label.
func orderChannelMembers(tx *sql.Tx) error {
	_, err := tx.Exec(`
ALTER TABLE channel_members ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
UPDATE channel_members SET position = (
    SELECT n FROM (
        SELECT cm.channel_id AS channel, cm.session_id AS member,
               ROW_NUMBER() OVER (PARTITION BY cm.channel_id ORDER BY cm.session_id != c.first_member, s.label, cm.session_id) AS n
          FROM channel_members cm JOIN channels c ON c.id = cm.channel_id LEFT JOIN sessions s ON s.id = cm.session_id)
     WHERE channel = channel_members.channel_id AND member = channel_members.session_id);
ALTER TABLE channels DROP COLUMN first_member;`)
	return err
}

// addSessionLean marks a session born with only what lich hands it, none of
// the person's own MCP servers or memory (SetSessionLean), and marks so the
// channel seats and routine sessions already recorded, which a restart reopens
// on their own row.
func addSessionLean(tx *sql.Tx) error {
	_, err := tx.Exec(`
ALTER TABLE sessions ADD COLUMN lean INTEGER NOT NULL DEFAULT 0;
UPDATE sessions SET lean = 1 WHERE id IN (
    SELECT seat FROM channel_members WHERE seat != ''
    UNION SELECT seat FROM routines WHERE seat != '');`)
	return err
}

// addChannelFiles is the attachments of a channel message, a JSON array of
// paths under the channel's drop directory.
func addChannelFiles(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE channel_messages ADD COLUMN files TEXT NOT NULL DEFAULT '[]'`)
	return err
}

// addSessionEffort is version 2: the reasoning effort a session was opened at,
// beside its model (SetSessionEffort).
func addSessionEffort(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN effort TEXT NOT NULL DEFAULT ''`)
	return err
}

// addSessionFolder is version 3: the folder a session is filed under, "" for
// one the user has not filed (SetSessionFolder). Folders are the sidebar's own
// grouping, above the one derived from the checkout: a folder gathers cards
// from any worktree, so the name has to live on the session rather than
// anywhere a path could be read off. The name is the identity — there is no
// folder row to point at, so renaming one rewrites every session filed under it
// (RenameFolder) and a folder nothing is filed under has stopped existing.
//
// 0.53.0 shipped this column in legacyMigrations, a step every workspace that
// already existed had long since run, so it reached none of them and their
// every session read failed. A database that 0.53.0 created has the column
// already, and that duplicate is the one this step tolerates.
func addSessionFolder(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN folder TEXT NOT NULL DEFAULT ''`)
	if err != nil && migrationApplied(err) {
		return nil
	}
	return err
}

// addSessionUltracode is version 4: whether a session was opened with Claude
// Code's ultracode on (SetSessionUltracode). A flag rather than a birth value
// like the model, because Claude Code forgets it on --resume.
func addSessionUltracode(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN ultracode INTEGER NOT NULL DEFAULT 0`)
	return err
}

// addSessionSubagent is version 5: whether a session was opened as another
// session's subagent, on the row for the same reason as ultracode: every spawn
// of the worker, a resume included, must know it. Written as a 0/1 flag then;
// the same column now holds how deep the worker runs
// (SetSessionSubagentDepth), and a 1 written by an older lich reads as one
// level down, which is what it was.
func addSessionSubagent(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN subagent INTEGER NOT NULL DEFAULT 0`)
	return err
}

// addCostReported is version 6: whether a ledger row holds a figure its
// provider reported rather than one lich priced (ReplaceConversationCost). A
// Claude Code session is priced from its transcripts until its chat reports what
// Claude Code measured, so the rung is a fact of the row there, not of the
// provider (providers.CostSourceOf).
func addCostReported(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE session_costs ADD COLUMN reported INTEGER NOT NULL DEFAULT 0`)
	return err
}

// addSessionColor is version 7: the palette colour the user painted a card
// with, "" for one that follows the theme (SetSessionColor).
func addSessionColor(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN color TEXT NOT NULL DEFAULT ''`)
	return err
}

// addProviderSessionTombstones is version 8: the provider conversation ids
// whose session row lich deleted for good (ForgottenProviderSessions). A
// provider keeps its transcript after lich drops the row, so without this a
// listing of the conversations on disk cannot tell one the user threw away from
// one started outside lich.
//
// Triggers rather than a write beside each DELETE: a row goes through five
// paths, one of them a project's ON DELETE CASCADE that no Go code runs. A
// resume deletes and reinserts the same id inside one transaction, which is
// why an insert or a new id clears the stone: the set holds ids no row holds.
func addProviderSessionTombstones(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE provider_session_tombstones (
    provider_session_id TEXT NOT NULL PRIMARY KEY
);
CREATE TRIGGER sessions_tombstone_ad AFTER DELETE ON sessions
WHEN old.provider_session_id <> '' BEGIN
    INSERT OR IGNORE INTO provider_session_tombstones VALUES (old.provider_session_id);
END;
CREATE TRIGGER sessions_tombstone_ai AFTER INSERT ON sessions BEGIN
    DELETE FROM provider_session_tombstones WHERE provider_session_id = new.provider_session_id;
END;
CREATE TRIGGER sessions_tombstone_au AFTER UPDATE OF provider_session_id ON sessions BEGIN
    DELETE FROM provider_session_tombstones WHERE provider_session_id = new.provider_session_id;
END;`)
	return err
}

// addSessionProfile is version 9: the Claude Code profile a session runs in
// (SetSessionProfile), "" for Personal, which is what every row before profiles
// ran in.
func addSessionProfile(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN profile TEXT NOT NULL DEFAULT ''`)
	return err
}

// addSessionForked is version 10: whether the session was born branching
// another's conversation (MarkForked). The origin columns cannot say it: a
// delegate and a subagent card carry an origin too.
func addSessionForked(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN forked INTEGER NOT NULL DEFAULT 0`)
	return err
}

// addProjectServices is version 11: the commands a project runs as services
// (internal/services), each on a PTY of its own and outside the session list.
// A name is unique within its project because the tray and the footer tell
// services apart by it.
func addProjectServices(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE project_services (
    id              TEXT    NOT NULL PRIMARY KEY,
    project_id      TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name            TEXT    NOT NULL,
    command         TEXT    NOT NULL,
    start_with_lich INTEGER NOT NULL DEFAULT 0,
    position        INTEGER NOT NULL DEFAULT 0,
    UNIQUE (project_id, name)
)`)
	return err
}

// addThreadFixes is version 12: the review threads handed to a session and
// waiting for the pull request's next push, which resolves them
// (project.WatchThreadFixes). It outlives the window, because the push comes
// whenever the agent gets there.
func addThreadFixes(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE thread_fixes (
    thread_id  TEXT    NOT NULL PRIMARY KEY,
    path       TEXT    NOT NULL,
    number     INTEGER NOT NULL,
    comment_id INTEGER NOT NULL,
    head       TEXT    NOT NULL
)`)
	return err
}

// NewerSchemaError is an open refused because the database was written by a
// newer lich than this one. Opening it anyway would let this binary write its
// defaults over columns it does not know about, so it is not opened at all.
type NewerSchemaError struct {
	Found int
	Known int
}

func (e *NewerSchemaError) Error() string {
	return fmt.Sprintf(
		"the workspace database is at schema version %d, but this lich only knows up to version %d. "+
			"It was last opened by a newer lich: install that version (or a later one) to open it",
		e.Found, e.Known)
}

// addSessionWatch is version 13: who parked a scheduled prompt, and the
// condition a session waits on (api.SessionWatch).
func addSessionWatch(tx *sql.Tx) error {
	for _, column := range []string{
		`scheduled_by TEXT NOT NULL DEFAULT ''`,
		`watch_on TEXT NOT NULL DEFAULT ''`,
		`watch_prompt TEXT NOT NULL DEFAULT ''`,
		`watch_by TEXT NOT NULL DEFAULT ''`,
		`watch_runs INTEGER NOT NULL DEFAULT 0`,
		`watch_pr INTEGER NOT NULL DEFAULT 0`,
		`watch_seen TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN ` + column); err != nil {
			return err
		}
	}
	return nil
}

// addSessionFilesID is version 14: the key a session's directories on disk are
// named by (SessionFilesKey), "" for the session's own id. A resume gives the
// row a fresh id and carries this over, so a dropped copy's or an artifact's
// path said in the conversation keeps naming the file.
func addSessionFilesID(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN files_id TEXT NOT NULL DEFAULT ''`)
	return err
}

// markLichContinuations is version 15: a parked prompt records who parked it
// (scheduled_by), and lich's continuation of a turn a usage limit ended used to
// be told from a person's by its words alone. A continuation parked before this
// step is marked from them, in every language it could have been parked in.
func markLichContinuations(tx *sql.Tx) error {
	texts := slices.Clone(legacyResumePrompts)
	for _, lang := range prompt.Langs {
		texts = append(texts, prompt.For(lang).ResumePrompt)
	}
	for _, text := range texts {
		if _, err := tx.Exec(
			`UPDATE sessions SET scheduled_by = ? WHERE scheduled_by = '' AND scheduled_prompt = ?`,
			api.ScheduledByLich, text,
		); err != nil {
			return fmt.Errorf("mark lich continuations: %w", err)
		}
	}
	return nil
}

// legacyResumePrompts is the continuation in every language as builds before
// the notification envelope parked it, the words a row from before version 15
// holds.
var legacyResumePrompts = []string{
	"[lich] Your usage limit reset. Continue the task you were working on.",
	"[lich] O seu limite de uso foi renovado. Continue a tarefa em que você estava trabalhando.",
	"[lich] Tu límite de uso se restableció. Continúa la tarea en la que estabas trabajando.",
	"[lich] 你的用量上限已重置。请继续之前进行的任务。",
	"[lich] 利用上限がリセットされました。作業中だったタスクを続けてください。",
	"[lich] 사용량 한도가 초기화되었습니다. 하던 작업을 계속하세요.",
	"[lich] Ваш лимит использования сброшен. Продолжайте задачу, над которой работали.",
}

// addCostResponses is version 16: the provider responses a session's cost has
// billed, and the transcript that billed each (SaveCostResponses). A
// conversation branched inside the session's terminal copies its parent's
// responses into a transcript of its own, and the session runs on in it: the
// per-transcript ledger alone would bill that copy a second time.
func addCostResponses(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE session_cost_responses (
    session_id    TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    response_id   TEXT NOT NULL,
    transcript_id TEXT NOT NULL,
    PRIMARY KEY (session_id, response_id)
) WITHOUT ROWID`)
	return err
}

// markThreadFixCommits is version 17: a thread handed to a session waits for
// the commit its agent marks as the fix (project.MarkThreadFixed) rather than
// for any push. A thread sent before it keeps waiting with no commit, so no
// push resolves it on a fix nobody named.
func markThreadFixCommits(tx *sql.Tx) error {
	if _, err := tx.Exec(`ALTER TABLE thread_fixes DROP COLUMN head`); err != nil {
		return err
	}
	_, err := tx.Exec(`ALTER TABLE thread_fixes ADD COLUMN commit_sha TEXT NOT NULL DEFAULT ''`)
	return err
}

// addSessionView is version 18: whether a session is drawn as its terminal or
// as a chat (SetSessionView), "" for the terminal every session was before.
func addSessionView(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN view TEXT NOT NULL DEFAULT ''`)
	return err
}

// addSessionChatMode is version 19: the mode the person picked in a session's
// chat (SetSessionChatMode), "" for the provider's own.
func addSessionChatMode(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN chat_mode TEXT NOT NULL DEFAULT ''`)
	return err
}

// addViewedFiles is version 20: the files of a pull request ticked as viewed
// on the Pulls screen (MarkViewed), kept past a restart so a review picks up
// where it stopped. The hash is of the file's diff at the tick, never the diff.
func addViewedFiles(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE viewed_files (
    pr_url    TEXT    NOT NULL,
    path      TEXT    NOT NULL,
    hash      TEXT    NOT NULL,
    viewed_at INTEGER NOT NULL,
    PRIMARY KEY (pr_url, path)
) WITHOUT ROWID`)
	return err
}

// addSessionPullRequests is version 21: the pull requests linked to or
// unlinked from a session by hand (SaveSessionPullRequest), the latest word
// on each URL. The key is deferred because a resume re-keys a session by
// deleting its row, and the links move to the new id before that delete
// would cascade them away (reopen).
func addSessionPullRequests(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE session_pull_requests (
    session_id TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    pr_url     TEXT    NOT NULL,
    linked     INTEGER NOT NULL,
    at         INTEGER NOT NULL,
    forge      TEXT    NOT NULL,
    here       INTEGER NOT NULL,
    pr         TEXT    NOT NULL DEFAULT '',
    error      TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (session_id, pr_url)
) WITHOUT ROWID`)
	return err
}

// migrate brings db up to len(migrations), one transaction per step, each step
// stamping the version it reached. A crash between steps leaves a database at an
// earlier version that the next launch carries on from.
func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > len(migrations) {
		return &NewerSchemaError{Found: version, Known: len(migrations)}
	}
	for ; version < len(migrations); version++ {
		if err := migrateStep(db, version); err != nil {
			return fmt.Errorf("migrate schema to version %d: %w", version+1, err)
		}
	}
	return nil
}

func migrateStep(db *sql.DB, from int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := migrations[from](tx); err != nil {
		return err
	}
	// PRAGMA takes no bound parameters; the value is an int this code computed.
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, from+1)); err != nil {
		return err
	}
	return tx.Commit()
}

// legacyMigrations is version 1: every database before user_version existed,
// and every new one. It creates what is missing and retries the ALTERs lich
// used to run on each launch, which is why it has to tolerate the errors an
// already-applied ALTER raises. SQLite has no ADD COLUMN IF NOT EXISTS and no
// RENAME COLUMN IF EXISTS; migrations after this one run exactly once and need
// no such matching.
//
// The rename/add pair covers all three shapes a database can be in: created
// fresh with provider_session_id (rename finds nothing, add is a duplicate),
// created with the old claude_session_id (rename carries the ids over, add is
// a duplicate), or predating the column entirely (rename finds nothing, add
// creates it).
func legacyMigrations(tx *sql.Tx) error {
	if _, err := tx.Exec(schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	for _, stmt := range legacyAlters {
		if _, err := tx.Exec(stmt); err != nil && !migrationApplied(err) {
			return err
		}
	}
	// The terminal's own theme selection, from before one theme coloured both
	// surfaces. Nothing reads it, and a row left standing would hand whoever
	// gives the terminal a theme again a choice its user made under other rules.
	_, err := tx.Exec(`DELETE FROM settings WHERE key = 'appearance.terminalTheme'`)
	return err
}

var legacyAlters = []string{
	// 'claude' is providers.Claude spelled out: see the schema.
	`ALTER TABLE sessions ADD COLUMN kind TEXT NOT NULL DEFAULT 'claude'`,
	`ALTER TABLE sessions ADD COLUMN path TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions RENAME COLUMN claude_session_id TO provider_session_id`,
	`ALTER TABLE sessions ADD COLUMN provider_session_id TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN label_auto INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE sessions ADD COLUMN is_open INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE sessions ADD COLUMN position INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN model TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN entrypoint TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN origin_session_id TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN origin_label TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN sandbox TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN closed_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN scheduled_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN scheduled_prompt TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN unread INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN mcp_servers TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN parked_branch TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN fork_cost_offset REAL NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN sandbox_links TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN run INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE projects ADD COLUMN position INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE projects ADD COLUMN closed_seq INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE session_costs ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE session_texts ADD COLUMN truncated INTEGER NOT NULL DEFAULT 0`,
}

// addSessionBrought is version 22: what a subagent card brought of the user's
// setup at its spawn (SetSessionBrought), which its tooltip names.
func addSessionBrought(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE sessions ADD COLUMN brought TEXT NOT NULL DEFAULT ''`)
	return err
}

// addServers is version 23: the remote machines lich runs projects on over
// ssh (internal/servers), each as the user typed it for ssh.
func addServers(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE servers (
    id          TEXT    NOT NULL PRIMARY KEY,
    name        TEXT    NOT NULL,
    destination TEXT    NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0
)`)
	return err
}

// addServerSeen is version 24: when each server was last reached and the lich
// version it ran then, and whether it was connected when lich closed, which
// lich connects again on start.
func addServerSeen(tx *sql.Tx) error {
	for _, column := range []string{
		`seen_at INTEGER NOT NULL DEFAULT 0`,
		`seen_version TEXT NOT NULL DEFAULT ''`,
		`reconnect INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := tx.Exec(`ALTER TABLE servers ADD COLUMN ` + column); err != nil {
			return err
		}
	}
	return nil
}

// migrationApplied reports whether an ALTER TABLE failed because the migration
// had already been applied: the column exists, or the one to rename is gone.
func migrationApplied(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "duplicate column") || strings.Contains(msg, "no such column")
}

// addBotMCP is version 27: the library's MCP servers a bot switched on for
// itself, as a JSON array of their names (SetBotMCP).
func addBotMCP(tx *sql.Tx) error {
	_, err := tx.Exec(`ALTER TABLE bots ADD COLUMN mcp TEXT NOT NULL DEFAULT ''`)
	return err
}

// addBots is version 26: a session's role as a bot, its routines, their runs,
// and the channels sessions share. Every table keyed by a session moves with
// it on a resume, which re-keys the row (reopen).
func addBots(tx *sql.Tx) error {
	_, err := tx.Exec(`
CREATE TABLE bots (
    session_id    TEXT    PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    role          TEXT    NOT NULL,
    daily_limit   INTEGER NOT NULL,
    paused_until  INTEGER NOT NULL DEFAULT 0,
    paused_reason TEXT    NOT NULL DEFAULT '',
    failures      INTEGER NOT NULL DEFAULT 0,
    look          TEXT    NOT NULL DEFAULT '',
    -- The bot's home directory's name under <bots root>/<project id>, picked
    -- when it became a bot and never moved by a rename (internal/bots).
    home          TEXT    NOT NULL DEFAULT '',
    -- The session the bot ran in before its provider, model or effort last
    -- changed: that chat stays open, and offers to hand its work over.
    former        TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE routines (
    id          TEXT    PRIMARY KEY,
    session_id  TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    name        TEXT    NOT NULL,
    every_min   INTEGER NOT NULL DEFAULT 0,
    clock       TEXT    NOT NULL DEFAULT '',
    days        INTEGER NOT NULL DEFAULT 0,
    active_from TEXT    NOT NULL DEFAULT '',
    active_to   TEXT    NOT NULL DEFAULT '',
    prompt      TEXT    NOT NULL,
    check_cmd   TEXT    NOT NULL DEFAULT '',
    by          TEXT    NOT NULL DEFAULT '',
    anchor      INTEGER NOT NULL,
    last_due    INTEGER NOT NULL DEFAULT 0,
    event       TEXT    NOT NULL DEFAULT '',
    filter_base TEXT    NOT NULL DEFAULT '',
    filter_label TEXT   NOT NULL DEFAULT '',
    filter_drafts INTEGER NOT NULL DEFAULT 0,
    -- The keys an event routine saw on its last look, as a JSON array; '' for
    -- one that never looked, whose first look only learns what is there.
    seen        TEXT    NOT NULL DEFAULT '',
    -- A routine with a model or effort of its own runs in a session of its
    -- own born on them (seat), not in the bot's.
    model       TEXT    NOT NULL DEFAULT '',
    effort      TEXT    NOT NULL DEFAULT '',
    seat        TEXT    NOT NULL DEFAULT ''
);
CREATE TABLE routine_runs (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    routine_id   TEXT    NOT NULL,
    routine_name TEXT    NOT NULL,
    session_id   TEXT    NOT NULL REFERENCES sessions(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    started      INTEGER NOT NULL,
    ended        INTEGER NOT NULL DEFAULT 0,
    outcome      TEXT    NOT NULL,
    summary      TEXT    NOT NULL DEFAULT '',
    -- The session the run was delivered to, and the model and effort it ran on.
    chat         TEXT    NOT NULL DEFAULT '',
    model        TEXT    NOT NULL DEFAULT '',
    effort       TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX routine_runs_session ON routine_runs (session_id, started);
CREATE TABLE channels (
    id         TEXT    PRIMARY KEY,
    project_id TEXT    NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    topic      TEXT    NOT NULL DEFAULT '',
    first_member TEXT  NOT NULL DEFAULT '',
    person_read INTEGER NOT NULL DEFAULT 0,
    UNIQUE (project_id, name)
);
CREATE TABLE channel_members (
    channel_id TEXT    NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    session_id TEXT    NOT NULL,
    read_id    INTEGER NOT NULL DEFAULT 0,
    seat       TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (channel_id, session_id)
) WITHOUT ROWID;
CREATE TABLE channel_messages (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    channel_id   TEXT    NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    author       TEXT    NOT NULL,
    author_label TEXT    NOT NULL,
    at           INTEGER NOT NULL,
    kind         TEXT    NOT NULL,
    text         TEXT    NOT NULL,
    recipient    TEXT    NOT NULL DEFAULT '',
    seconds      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX channel_messages_channel ON channel_messages (channel_id, id);`)
	return err
}

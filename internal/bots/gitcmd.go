package bots

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// refKind is what a bare name in a push refspec names in the checkout: a
// branch, a tag, both, or neither (refBoth and refNone read as both).
type refKind int

const (
	refNone refKind = iota
	refBranch
	refTag
	refBoth
)

// refs answers what a push needs from the checkout it runs in.
type refs interface {
	kind(cwd, name string) refKind
	followTags(cwd string) bool
}

// shellWords are the separators that start another command on the same line.
var shellSeparators = []string{"&&", "||", ";", "|", "&", "\n"}

// wrappers run the command after them, with their own options first.
var wrappers = []string{"env", "sudo", "command", "exec", "time", "nohup", "xargs"}

// shells are the ones whose -c argument is a command line of its own.
var shells = []string{"sh", "bash", "zsh", "dash", "fish"}

// gitActions are the git actions a shell command line runs, of api.GitPush,
// api.GitTag and api.GitMerge, read word by word: a command a script or an
// alias runs inside is not seen (docs/ceilings.md).
func gitActions(line, cwd string, r refs) []string {
	var out []string
	for _, words := range splitCommands(line) {
		out = append(out, commandActions(words, cwd, r)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// commandActions classifies one command, its wrappers and env assignments
// skipped.
func commandActions(words []string, cwd string, r refs) []string {
	for len(words) > 0 && (strings.Contains(words[0], "=") || slices.Contains(wrappers, words[0])) {
		words = words[1:]
	}
	if len(words) == 0 {
		return nil
	}
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(words[0])), ".exe")
	args := words[1:]
	switch {
	case name == "git":
		return gitCommand(args, cwd, r)
	case name == "gh":
		return forgeCommand(args, "pr")
	case name == "glab":
		return forgeCommand(args, "mr")
	case slices.Contains(shells, name):
		if i := slices.Index(args, "-c"); i >= 0 && i+1 < len(args) {
			return gitActions(args[i+1], cwd, r)
		}
	}
	return nil
}

// gitOptionsWithValue are git's global options that take the next word.
var gitOptionsWithValue = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env"}

// gitCommand classifies git's arguments: only push moves anything.
func gitCommand(args []string, cwd string, r refs) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-C" && len(args) > 1 {
			cwd = joinDir(cwd, args[1])
		}
		if slices.Contains(gitOptionsWithValue, args[0]) {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "push" {
		return nil
	}
	return pushActions(args[1:], cwd, r)
}

func joinDir(cwd, dir string) string {
	if filepath.IsAbs(dir) || cwd == "" {
		return dir
	}
	return filepath.Join(cwd, dir)
}

// forgeCommand classifies gh's and glab's arguments, review being "pr" or "mr":
// merging a pull request, by its command or its API path, and creating a
// release, which creates its tag on the forge.
func forgeCommand(args []string, review string) []string {
	switch {
	case len(args) >= 2 && args[0] == review && args[1] == "merge":
		return []string{api.GitMerge}
	case len(args) >= 2 && args[0] == "release" && args[1] == "create":
		return []string{api.GitTag}
	case len(args) >= 1 && args[0] == "api" && slices.ContainsFunc(args[1:], mergePath):
		return []string{api.GitMerge}
	}
	return nil
}

// mergePath is a REST path that merges: GitHub's pulls/<n>/merge and
// repos/<r>/merges, GitLab's merge_requests/<n>/merge.
func mergePath(arg string) bool {
	p := strings.TrimSuffix(strings.SplitN(arg, "?", 2)[0], "/")
	return strings.HasSuffix(p, "/merges") ||
		(strings.HasSuffix(p, "/merge") && (strings.Contains(p, "/pulls/") || strings.Contains(p, "/merge_requests/")))
}

// mcpActions classifies an MCP tool by its name: the forges' servers name
// their merge tools so, whatever prefix the provider adds.
func mcpActions(tool string) []string {
	t := strings.ToLower(tool)
	if strings.Contains(t, "merge_pull_request") || strings.Contains(t, "merge_merge_request") {
		return []string{api.GitMerge}
	}
	return nil
}

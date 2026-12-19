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

// shellSeparators start another command on the same line, a command
// substitution's included.
var shellSeparators = []string{"&&", "||", ";", "|", "&", "\n", "$(", "`"}

// reserved are the shell's words that come before a command without being it.
var reserved = []string{"if", "then", "else", "elif", "fi", "do", "done", "while", "until", "for", "case", "esac", "!", "{", "}", "time"}

// wrappers run the command after them, each with the options that take the
// next word; timeout also takes its duration before the command.
var wrappers = map[string][]string{
	"env":     {"-u", "--unset", "-C", "--chdir"},
	"sudo":    {"-u", "-g", "-h", "-p", "-C", "-D", "-r", "-t", "-U"},
	"doas":    {"-u", "-C"},
	"nice":    {"-n", "--adjustment"},
	"timeout": {"-s", "--signal", "-k", "--kill-after"},
	"stdbuf":  {"-i", "-o", "-e"},
	"xargs":   {"-I", "-n", "-P", "-d", "-L", "-s", "-a", "-E"},
	"exec":    {"-a"},
	"command": nil,
	"nohup":   nil,
}

// shells are the ones whose -c argument is a command line of its own.
var shells = []string{"sh", "bash", "zsh", "dash", "fish", "ksh"}

// gitActions are the git actions a shell command line runs, of api.GitPush,
// api.GitTag and api.GitMerge, read word by word: a command a script, an
// alias or a function runs inside is not seen (docs/ceilings.md).
func gitActions(line, cwd string, r refs) []string {
	var out []string
	for _, words := range splitCommands(line) {
		out = append(out, commandActions(words, cwd, r)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// commandActions classifies one command, past its env assignments, reserved
// words and wrappers.
func commandActions(words []string, cwd string, r refs) []string {
	words = commandWords(words)
	if len(words) == 0 {
		return nil
	}
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(words[0])), ".exe")
	args := words[1:]
	switch {
	case name == "git":
		return gitCommand(args, cwd, r)
	case name == "gh":
		return forgeCommand(args, "pr", "repo")
	case name == "glab":
		return forgeCommand(args, "mr", "mr")
	case slices.Contains(shells, name):
		if i := slices.IndexFunc(args, isCommandFlag); i >= 0 && i+1 < len(args) {
			return gitActions(args[i+1], cwd, r)
		}
	}
	return nil
}

// commandWords drops what stands before a command: VAR=value, the shell's
// reserved words, and wrappers with their options.
func commandWords(words []string) []string {
	for len(words) > 0 {
		w := words[0]
		opts, wrapper := wrappers[w]
		switch {
		case !strings.HasPrefix(w, "-") && strings.Contains(w, "="), slices.Contains(reserved, w):
			words = words[1:]
		case wrapper:
			words = wrapperArgs(w, opts, words[1:])
		default:
			return words
		}
	}
	return nil
}

// wrapperArgs skips a wrapper's options, and timeout's duration.
func wrapperArgs(name string, opts, args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "--" {
			args = args[1:]
			break
		}
		if slices.Contains(opts, args[0]) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if name == "timeout" && len(args) > 0 {
		args = args[1:]
	}
	return args
}

// isCommandFlag is -c, alone or among a shell's combined flags (-lc).
func isCommandFlag(arg string) bool {
	return strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c")
}

// gitOptionsWithValue are git's global options that take the next word.
var gitOptionsWithValue = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env"}

// gitCommand classifies git's arguments: only push moves anything. A -c of
// push.followTags stands in for the checkout's.
func gitCommand(args []string, cwd string, r refs) []string {
	follow := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if len(args) > 1 {
			switch args[0] {
			case "-C":
				cwd = joinDir(cwd, args[1])
			case "-c":
				if k, v, _ := strings.Cut(args[1], "="); strings.EqualFold(k, "push.followTags") {
					follow = strings.ToLower(v)
				}
			}
		}
		if slices.Contains(gitOptionsWithValue, args[0]) {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "push" {
		return nil
	}
	followTags := func() bool {
		if follow != "" {
			return follow == "true" || follow == "1" || follow == "yes" || follow == "on"
		}
		return r.followTags(cwd)
	}
	return pushActions(args[1:], cwd, r, followTags)
}

func joinDir(cwd, dir string) string {
	if filepath.IsAbs(dir) || cwd == "" {
		return dir
	}
	return filepath.Join(cwd, dir)
}

// forgeCommand classifies gh's and glab's arguments, review being "pr" or
// "mr" and create the command whose --push pushes ("repo" on gh, "mr" on
// glab): merging a pull request, by its command, its alias, a REST path or a
// GraphQL mutation; creating a release, which creates its tag on the forge.
func forgeCommand(args []string, review, create string) []string {
	if len(args) >= 1 && args[0] == "api" && slices.ContainsFunc(args[1:], mergeCall) {
		return []string{api.GitMerge}
	}
	if len(args) < 2 {
		return nil
	}
	switch {
	case args[0] == review && (args[1] == "merge" || args[1] == "accept"):
		return []string{api.GitMerge}
	case args[0] == "release" && (args[1] == "create" || args[1] == "new"):
		return []string{api.GitTag}
	case args[0] == create && args[1] == "create" && slices.Contains(args, "--push"):
		return []string{api.GitPush}
	}
	return nil
}

// mergeMutations are the forges' GraphQL mutations that merge.
var mergeMutations = []string{"mergePullRequest", "enablePullRequestAutoMerge", "mergeRequestAccept"}

// mergeCall is an API argument that merges: GitHub's pulls/<n>/merge and
// repos/<r>/merges, GitLab's merge_requests/<n>/merge, or a merging mutation.
func mergeCall(arg string) bool {
	if slices.ContainsFunc(mergeMutations, func(m string) bool { return strings.Contains(arg, m) }) {
		return true
	}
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

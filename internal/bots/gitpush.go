package bots

import (
	"slices"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// pushOptionsWithValue are git push's options that take the next word when
// written without "=".
var pushOptionsWithValue = []string{"-o", "--push-option", "--repo", "--receive-pack", "--exec"}

// pushActions classifies git push's arguments: the first word that is no
// option is the remote, the rest are refspecs.
func pushActions(args []string, cwd string, r refs, followTags func() bool) []string {
	var out, specs []string
	tags, follow, noFollow, remote := false, false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--tags":
			tags = true
		case a == "--follow-tags":
			follow = true
		case a == "--no-follow-tags":
			noFollow = true
		case a == "--mirror":
			out = append(out, api.GitPush, api.GitTag)
		case a == "--all" || a == "--branches":
			out = append(out, api.GitPush)
		case slices.Contains(pushOptionsWithValue, a):
			i++
		case strings.HasPrefix(a, "-"):
		case !remote:
			remote = true
		default:
			specs = append(specs, a)
		}
	}
	if len(specs) > 0 {
		out = append(out, refspecActions(specs, cwd, r)...)
	} else if !tags {
		// Alone, --tags pushes the tags only; anything else pushes the branch
		// push.default picks.
		out = append(out, api.GitPush)
	}
	// Tags ride along with --tags, and with a branch under --follow-tags or
	// push.followTags, which git applies to every push.
	if tags || slices.Contains(out, api.GitPush) && !noFollow && (follow || followTags()) {
		out = append(out, api.GitTag)
	}
	return out
}

// refspecActions classifies refspecs: "tag <name>" and a refs/tags/ side are a
// tag, a refs/heads/ side or HEAD a branch, and a bare name what the checkout
// holds by that name; a name it holds as both, or not at all, counts as both.
func refspecActions(specs []string, cwd string, r refs) []string {
	var out []string
	for i := 0; i < len(specs); i++ {
		if specs[i] == "tag" {
			out = append(out, api.GitTag)
			i++
			continue
		}
		src, dst, _ := strings.Cut(strings.TrimPrefix(specs[i], "+"), ":")
		out = append(out, refActions(src, dst, cwd, r)...)
	}
	return out
}

func refActions(src, dst, cwd string, r refs) []string {
	for _, side := range []string{src, dst} {
		switch {
		case strings.HasPrefix(side, "refs/tags/"):
			return []string{api.GitTag}
		case strings.HasPrefix(side, "refs/heads/"):
			return []string{api.GitPush}
		}
	}
	name := src
	if name == "" {
		name = dst
	}
	if name == "HEAD" || name == "@" {
		return []string{api.GitPush}
	}
	switch r.kind(cwd, name) {
	case refBranch:
		return []string{api.GitPush}
	case refTag:
		return []string{api.GitTag}
	}
	return []string{api.GitPush, api.GitTag}
}

// splitCommands breaks a shell line into its commands' words, honouring
// quotes and backslashes: a separator inside quotes is part of a word.
func splitCommands(line string) [][]string {
	var out [][]string
	var words []string
	var word strings.Builder
	inWord := false
	flushWord := func() {
		if inWord {
			words = append(words, word.String())
		}
		word.Reset()
		inWord = false
	}
	flushCommand := func() {
		flushWord()
		if len(words) > 0 {
			out = append(out, words)
		}
		words = nil
	}
	for i := 0; i < len(line); i++ {
		if sep := separatorAt(line, i); sep != "" {
			flushCommand()
			i += len(sep) - 1
			continue
		}
		i = readChar(line, i, &word, &inWord, flushWord)
	}
	flushCommand()
	return out
}

func separatorAt(line string, i int) string {
	for _, sep := range shellSeparators {
		if strings.HasPrefix(line[i:], sep) {
			return sep
		}
	}
	return ""
}

// readChar takes the character at i into word, a quoted run whole, and
// returns the index of the last byte it took.
func readChar(line string, i int, word *strings.Builder, inWord *bool, flush func()) int {
	c := line[i]
	switch {
	case c == ' ' || c == '\t' || c == '(' || c == ')':
		flush()
	case c == '\\' && i+1 < len(line):
		word.WriteByte(line[i+1])
		*inWord = true
		return i + 1
	case c == '\'' || c == '"':
		end := strings.IndexByte(line[i+1:], c)
		if end < 0 {
			end = len(line) - i - 1
		}
		word.WriteString(line[i+1 : i+1+end])
		*inWord = true
		return min(i+1+end, len(line)-1)
	default:
		word.WriteByte(c)
		*inWord = true
	}
	return i
}

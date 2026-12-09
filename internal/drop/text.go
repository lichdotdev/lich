package drop

import (
	"regexp"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/shquote"
)

// UnderText is text with files' paths under it as a drop pastes them at the
// terminal: on one line, quoted where they need it, the notices under them.
func UnderText(text string, files []api.DropAttachment) string {
	if len(files) == 0 {
		return text
	}
	paths := make([]string, len(files))
	lines := []string{""}
	for i, f := range files {
		paths[i] = QuotePath(f.Path)
		if f.Notice != "" {
			lines = append(lines, f.Notice)
		}
	}
	lines[0] = strings.Join(paths, " ")
	block := strings.Join(lines, "\n")
	if text == "" {
		return block
	}
	return text + "\n\n" + block
}

var plainPath = regexp.MustCompile(`^[\w@%+=:,./\\-]+$`)

// QuotePath keeps a path with a space one piece. The message goes to a model,
// not a shell, so one rule serves every system.
func QuotePath(path string) string {
	if plainPath.MatchString(path) {
		return path
	}
	return shquote.Quote(path)
}

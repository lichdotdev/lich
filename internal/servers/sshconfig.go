package servers

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// maxIncludeDepth is how deep Include nests before it is ignored; ssh's own
// limit (READCONF_MAX_DEPTH in OpenSSH's readconf.c).
const maxIncludeDepth = 16

// sshHosts is every Host ~/.ssh/config names outright, in the order it names
// them, with the User and HostName set under it. A pattern (*, ?, !) is left
// out: it names no machine to connect to.
func (s *Service) sshHosts() []api.SSHHost {
	dir := filepath.Join(s.home, ".ssh")
	r := hostReader{dir: dir, home: s.home, seen: map[string]int{}}
	r.read(filepath.Join(dir, "config"), 0)
	return r.hosts
}

type hostReader struct {
	dir, home string
	hosts     []api.SSHHost
	seen      map[string]int
}

func (r *hostReader) read(path string, depth int) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var block []int
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, args := configLine(sc.Text())
		switch key {
		case "host":
			block = r.declare(args)
		case "match":
			block = nil
		case "user", "hostname":
			r.set(block, key, args)
		case "include":
			if depth < maxIncludeDepth {
				r.include(args, depth)
			}
		}
	}
}

// declare adds each plain host of a Host line, and returns the indexes the
// lines under it set.
func (r *hostReader) declare(names []string) []int {
	var block []int
	for _, name := range names {
		if strings.ContainsAny(name, "*?!") {
			continue
		}
		i, ok := r.seen[name]
		if !ok {
			i = len(r.hosts)
			r.seen[name] = i
			r.hosts = append(r.hosts, api.SSHHost{Name: name})
		}
		block = append(block, i)
	}
	return block
}

// set records a User or HostName for a block; as in ssh, the first value
// given wins.
func (r *hostReader) set(block []int, key string, args []string) {
	if len(args) == 0 {
		return
	}
	for _, i := range block {
		field := &r.hosts[i].User
		if key == "hostname" {
			field = &r.hosts[i].HostName
		}
		if *field == "" {
			*field = args[0]
		}
	}
}

func (r *hostReader) include(patterns []string, depth int) {
	for _, p := range patterns {
		if rest, ok := strings.CutPrefix(p, "~/"); ok {
			p = filepath.Join(r.home, rest)
		} else if !filepath.IsAbs(p) {
			p = filepath.Join(r.dir, p)
		}
		matches, _ := filepath.Glob(p)
		for _, m := range matches {
			r.read(m, depth+1)
		}
	}
}

// configLine splits an ssh_config line into its lowercased keyword and its
// arguments, quotes taken off. A comment or a blank line has no keyword.
func configLine(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), nil
	}
	key, rest := line[:i], strings.TrimSpace(line[i:])
	rest = strings.TrimPrefix(rest, "=")
	args := strings.Fields(rest)
	for i, a := range args {
		args[i] = strings.Trim(a, `"`)
	}
	return strings.ToLower(key), args
}

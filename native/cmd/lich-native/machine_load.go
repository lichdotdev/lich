package main

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// procUse is what one or several processes take of the machine: %cpu as ps
// tells it, a hundred per core, and resident KiB.
type procUse struct {
	name  string
	count int
	cpu   float64
	rssKB int64
}

func (p procUse) String() string {
	return fmt.Sprintf("%s x%d cpu %.0f%% rss %d MiB", p.name, p.count, p.cpu, p.rssKB>>10)
}

type proc struct {
	parent int
	procUse
}

// webKitProcess starts the name of each process a page runs in. launchd
// starts them, not lich-browser, so Safari's count among them.
const webKitProcess = "com.apple.WebKit."

// loadByProcess sums the lines of `ps -axo pid=,ppid=,%cpu=,rss=,comm=`, the
// largest memory first. The log gets sent to strangers, so only what lich
// starts and what draws its pages goes by name; the rest is "other".
func loadByProcess(ps string) []procUse {
	procs := map[int]proc{}
	for line := range strings.Lines(ps) {
		if pid, p, ok := parseProc(line); ok {
			procs[pid] = p
		}
	}
	sums := map[string]procUse{}
	for pid, p := range procs {
		name := "other"
		switch {
		case strings.HasPrefix(p.name, webKitProcess):
			name = "WebKit"
		case p.name == "WindowServer" || underLich(procs, pid):
			name = p.name
		}
		s := sums[name]
		sums[name] = procUse{name: name, count: s.count + 1, cpu: s.cpu + p.cpu, rssKB: s.rssKB + p.rssKB}
	}
	return slices.SortedFunc(maps.Values(sums), func(a, b procUse) int {
		return cmp.Or(cmp.Compare(b.rssKB, a.rssKB), cmp.Compare(a.name, b.name))
	})
}

func parseProc(line string) (pid int, p proc, ok bool) {
	f := strings.Fields(line)
	if len(f) < 5 {
		return 0, proc{}, false
	}
	pid, err := strconv.Atoi(f[0])
	parent, errParent := strconv.Atoi(f[1])
	// ps writes the locale's decimal separator.
	cpu, errCPU := strconv.ParseFloat(strings.Replace(f[2], ",", ".", 1), 64)
	rss, errRSS := strconv.ParseInt(f[3], 10, 64)
	if err != nil || errParent != nil || errCPU != nil || errRSS != nil {
		return 0, proc{}, false
	}
	return pid, proc{parent: parent, name: path.Base(strings.Join(f[4:], " ")), cpu: cpu, rssKB: rss}, true
}

// underLich is whether pid is lich's own or runs under it. ps reads the
// table while it changes, so a reused pid can close a loop: the walk ends
// after as many steps as there are processes.
func underLich(procs map[int]proc, pid int) bool {
	for range len(procs) {
		p, ok := procs[pid]
		if !ok {
			return false
		}
		if p.name == "lich" || p.name == "lich-native" || p.name == "lich-browser" {
			return true
		}
		pid = p.parent
	}
	return false
}

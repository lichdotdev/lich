package services

import (
	"regexp"
)

// urlSeenMax is how much of a run's latest output is kept while no address
// was found yet: enough for one line with an address split over two reads.
const urlSeenMax = 512

var (
	// ansiEscape is a CSI sequence: dev servers color their banners, and a
	// color change can sit inside the address.
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// localURL is an address on this machine with a port, the one a dev
	// server prints for its page. Other hosts are left out: a log line that
	// names a registry or an API is not where the service listens.
	localURL = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\]):[0-9]{2,5}(?:/[^\s"'<>()]*)?`)
)

// firstLocalURL is the first local address in out, "" for none.
func firstLocalURL(out []byte) string {
	return string(localURL.Find(ansiEscape.ReplaceAll(out, nil)))
}

// printed searches run gen of service id's output for its address until it
// finds one, and publishes it then.
func (s *Service) printed(id string, gen int, chunk []byte) {
	s.mu.Lock()
	r := s.runs[id]
	if r == nil || r.gen != gen || r.url != "" {
		s.mu.Unlock()
		return
	}
	r.seen = append(r.seen, chunk...)
	r.url = firstLocalURL(r.seen)
	if r.url == "" {
		r.seen = r.seen[max(0, len(r.seen)-urlSeenMax):]
		s.mu.Unlock()
		return
	}
	r.seen = nil
	s.mu.Unlock()
	s.publish()
}

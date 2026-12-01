package servers

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/lichdotdev/lich/internal/ghrelease"
)

const (
	releaseBase = "https://github.com/lichdotdev/lich/releases/download/"
	// downloadTimeout bounds a release download, a hang stop and not a pace,
	// as an app update's (internal/appupdate).
	downloadTimeout = 5 * time.Minute
)

// downloadRelease fetches this version's release archive for linux/arch into
// a temporary file and checks it against the release's checksums.
func (s *Service) downloadRelease(arch string) (*upload, int64, error) {
	tag := "v" + s.version
	name := "lich-" + tag + "-linux-" + arch + ".tar.zst"
	sums, err := s.get(s.releaseBase+tag+"/checksums.txt", ghrelease.BodyLimit)
	if err != nil {
		return nil, 0, err
	}
	want := checksum(string(sums), name)
	if want == "" {
		return nil, 0, fmt.Errorf("lich %s has no release build for linux/%s; a lich built for linux/%s installs itself", s.version, arch, arch)
	}
	f, err := os.CreateTemp("", "lich-release-")
	if err != nil {
		return nil, 0, err
	}
	u := &upload{File: f, archive: true}
	size, err := s.fetchInto(f, s.releaseBase+tag+"/"+name, want)
	if err != nil {
		_ = u.Close()
		return nil, 0, err
	}
	return u, size, nil
}

func (s *Service) fetchInto(f *os.File, url, want string) (int64, error) {
	resp, err := ghrelease.Get(s.http, url)
	if err != nil {
		return 0, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, h), resp.Body)
	if err != nil {
		return 0, fmt.Errorf("download %s: %w", url, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return 0, fmt.Errorf("download %s: checksum %s, the release says %s", url, got, want)
	}
	_, err = f.Seek(0, io.SeekStart)
	return size, err
}

func (s *Service) get(url string, limit int64) ([]byte, error) {
	resp, err := ghrelease.Get(s.http, url)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// checksum is name's sha256 in a sha256sum listing, "" when it is not there.
func checksum(sums, name string) string {
	for line := range strings.Lines(sums) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0]
		}
	}
	return ""
}

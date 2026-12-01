package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/lichdotdev/lich/browserwire"
)

// coldStart bounds the first page a fresh Windows runner loads: WebView2's
// runtime starting cold took 5.7 to 14.2 s across eight runners, against the
// 0.5 to 1.3 s of every load after it, and waitFor is 15 s.
const coldStart = 60 * time.Second

// warmUp loads one page in a lich-browser and waits for it, so the runtime's
// cold start lands before the tests and outside their waits.
func warmUp(bin string) error {
	dir, err := os.MkdirTemp("", "lich-browser-warm-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command(bin)
	cmd.Env = browserEnv()
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer cmd.Wait()
	defer in.Close()
	params, _ := json.Marshal(browserwire.OpenParams{Page: "warm", URL: "data:text/html,", Scale: 1, W: 100, H: 100, Downloads: dir})
	line, _ := json.Marshal(browserwire.Request{ID: 1, Method: browserwire.Open, Params: params})
	if _, err := in.Write(append(line, '\n')); err != nil {
		return err
	}
	loaded := make(chan error, 1)
	go func() { loaded <- awaitLoad(out, "warm") }()
	select {
	case err := <-loaded:
		return err
	case <-time.After(coldStart):
		return fmt.Errorf("no load in %v", coldStart)
	}
}

// awaitLoad reads the wire until page's load finishes.
func awaitLoad(out io.Reader, page string) error {
	lines := bufio.NewScanner(out)
	lines.Buffer(nil, maxLine)
	for lines.Scan() {
		var m browserwire.Message
		if json.Unmarshal(lines.Bytes(), &m) != nil {
			continue
		}
		if m.Error != "" {
			return errors.New(m.Error)
		}
		var l browserwire.LoadEvent
		if m.Event == browserwire.EventLoad && json.Unmarshal(m.Params, &l) == nil && l.Page == page && l.Step == browserwire.LoadFinished {
			return nil
		}
	}
	return errors.New("lich-browser ended before the page loaded")
}

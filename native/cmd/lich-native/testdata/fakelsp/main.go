// Command fakelsp is the language server TestASaveTellsTheLanguageServer
// runs: it answers initialize and shutdown, exits on exit and writes every
// method it is sent, a line each, to "methods" beside its own executable.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type message struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	logPath := filepath.Join(filepath.Dir(exe), "methods")
	in := bufio.NewReader(os.Stdin)
	for {
		msg, err := read(in)
		if err != nil {
			return
		}
		logMethod(logPath, msg.Method)
		if msg.Method == "exit" {
			return
		}
		if msg.ID != nil && msg.Method != "" {
			answer(msg)
		}
	}
}

func read(in *bufio.Reader) (message, error) {
	n := 0
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return message{}, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if v, ok := strings.CutPrefix(strings.ToLower(line), "content-length:"); ok {
			n, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(in, body); err != nil {
		return message{}, err
	}
	var msg message
	err := json.Unmarshal(body, &msg)
	return msg, err
}

func logMethod(path, method string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	fmt.Fprintln(f, method)
}

func answer(msg message) {
	var result any
	if msg.Method == "initialize" {
		result = map[string]any{"capabilities": map[string]any{
			"textDocumentSync": map[string]any{"openClose": true, "change": 1, "save": true}}}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": result})
	fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

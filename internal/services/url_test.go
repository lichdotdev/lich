package services

import "testing"

func TestFirstLocalURLFindsWhereTheServiceListens(t *testing.T) {
	for _, c := range []struct{ out, want string }{
		{"  VITE v7.1  ready\r\n  \x1b[32m➜\x1b[39m  Local:   \x1b[36mhttp://localhost:\x1b[1m5173\x1b[22m/\x1b[39m\r\n", "http://localhost:5173/"},
		{"Listening on http://127.0.0.1:8080\n", "http://127.0.0.1:8080"},
		{"ready - started server on 0.0.0.0:3000, url: http://0.0.0.0:3000\n", "http://0.0.0.0:3000"},
		{"Serving HTTP on :: port 8000 (http://[::]:8000/) ...", "http://[::]:8000/"},
		{"https://localhost:8443/app?x=1 up", "https://localhost:8443/app?x=1"},
		{"fetching https://registry.npmjs.org/vite\n", ""},
		{"Network: http://192.168.1.20:5173/\n", ""},
		{"http://localhost/ has no port", ""},
	} {
		if got := firstLocalURL([]byte(c.out)); got != c.want {
			t.Errorf("firstLocalURL(%q) = %q, want %q", c.out, got, c.want)
		}
	}
}

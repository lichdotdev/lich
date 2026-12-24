package main

import (
	"slices"
	"testing"
)

func TestLoadByProcessNamesWhatLichStartsAndNothingElse(t *testing.T) {
	ps := `    1     0   0.1   20480 /sbin/launchd
  100     1   1.0  102400 /Applications/Lich.app/Contents/MacOS/lich
  101   100   5.5  512000 /Applications/Lich.app/Contents/MacOS/lich-native
  102   100  10,0  204800 /Applications/Lich.app/Contents/MacOS/lich-browser
  110   100   0.0    1024 /bin/zsh
  111   110  90.0 1048576 /Users/me/My Tools/node
  112   100  10.0 1048576 node
  200     1  80.0  307200 /System/WebKit.framework/XPCServices/com.apple.WebKit.WebContent
  201     1   0.0  102400 /System/WebKit.framework/XPCServices/com.apple.WebKit.GPU
  300     1  40.0   51200 /System/Library/WindowServer
  400     1   2.0   40960 /Applications/Private Thing.app/Contents/MacOS/Private Thing
  500   501   0.0       0 loop
  501   500   0.0       0 loop
garbage
`
	var got []string
	for _, p := range loadByProcess(ps) {
		got = append(got, p.String())
	}
	want := []string{
		"node x2 cpu 100% rss 2048 MiB",
		"lich-native x1 cpu 6% rss 500 MiB",
		"WebKit x2 cpu 80% rss 400 MiB",
		"lich-browser x1 cpu 10% rss 200 MiB",
		"lich x1 cpu 1% rss 100 MiB",
		"other x4 cpu 2% rss 60 MiB",
		"WindowServer x1 cpu 40% rss 50 MiB",
		"zsh x1 cpu 0% rss 1 MiB",
	}
	if !slices.Equal(got, want) {
		t.Errorf("loadByProcess =\n%q\nwant\n%q", got, want)
	}
}

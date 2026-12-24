package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"testing"
	"time"

	"github.com/lichdotdev/lich/browserwire"
)

// framesPage counts its animation frames, keeps the longest time between two
// of them and notes each change of its visibility.
const framesPage = `data:text/html,<input id=field><script>
let frames = 0, last = performance.now(), gap = 0;
const seen = [];
document.addEventListener('visibilitychange', () => seen.push(document.visibilityState));
const step = () => {
	const now = performance.now();
	gap = Math.max(gap, now - last);
	last = now; frames++;
	requestAnimationFrame(step);
};
requestAnimationFrame(step);
</script>`

func TestAPageAtRestDrawsNothingUntilTheNextRequest(t *testing.T) {
	c := start(t)
	var hello browserwire.HelloResult
	c.must(browserwire.Hello, nil, &hello)
	if !hello.Rests {
		t.Fatal("hello says pages do not rest")
	}
	c.open("b1", framesPage, 400, 300, 1)
	const drawn = "new Promise(r => { const from = frames; const look = () => frames > from + 5 ? r(true) : setTimeout(look, 10); look(); })"
	c.eval("b1", drawn)
	c.eval("b1", "gap = 0")

	const resting = 2 * time.Second
	c.must(browserwire.Rest, browserwire.PageParams{Page: "b1"}, nil)
	time.Sleep(resting)

	c.eval("b1", drawn)
	var got struct {
		Gap  float64
		Seen []string
		Now  string
	}
	if err := json.Unmarshal([]byte(c.eval("b1", "({gap, seen, now: document.visibilityState})")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Gap < float64(resting.Milliseconds())*3/4 {
		t.Errorf("the longest time without a frame was %.0f ms, want near the %s at rest", got.Gap, resting)
	}
	if len(got.Seen) != 2 || got.Seen[0] != "hidden" || got.Seen[1] != "visible" || got.Now != "visible" {
		t.Errorf("the page saw itself %v and now %s, want hidden, then visible", got.Seen, got.Now)
	}
}

func TestAPageAtRestTakesInputAndIsCaptured(t *testing.T) {
	c := start(t)
	c.open("b1", framesPage, 400, 300, 1)
	c.eval("b1", "field.focus()")
	c.must(browserwire.Rest, browserwire.PageParams{Page: "b1"}, nil)
	time.Sleep(time.Second)
	c.must(browserwire.Text, browserwire.TextParams{Page: "b1", Text: "awake"}, nil)
	if got := c.eval("b1", "field.value"); got != `"awake"` {
		t.Errorf("the field holds %s, want what was typed", got)
	}

	c.eval("b1", "document.body.style.background = 'rgb(255, 0, 0)'")
	c.must(browserwire.Rest, browserwire.PageParams{Page: "b1"}, nil)
	time.Sleep(time.Second)
	var shot browserwire.SnapshotResult
	c.must(browserwire.Snapshot, browserwire.SnapshotParams{Page: "b1"}, &shot)
	img, err := png.Decode(bytes.NewReader(shot.PNG))
	if err != nil {
		t.Fatal(err)
	}
	// Red whatever the screen's color profile makes of it.
	if r, g, b, _ := img.At(300, 250).RGBA(); r < 0xc000 || g > 0x5000 || b > 0x5000 {
		t.Errorf("the capture shows %x %x %x, want the page's red", r, g, b)
	}
}

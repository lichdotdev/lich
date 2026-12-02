package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/pagescript"
)

// evalFunc runs a script expression in a page and decodes its value into
// out, nil to drop it. Every engine's page reads the page through the same
// scripts, each with its own evalFunc.
type evalFunc func(ctx context.Context, expr string, out any) error

// indexCounter is the element index pageInfoScript hands out next.
type indexCounter struct {
	mu   sync.Mutex
	next int
}

func (c *indexCounter) IndexNext() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.next
}

func (c *indexCounter) SetIndexNext(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next = n
}

func readInfo(ctx context.Context, eval evalFunc, idx *indexCounter, within string) (PageInfo, error) {
	arg, err := json.Marshal(within)
	if err != nil {
		return PageInfo{}, err
	}
	base := idx.IndexNext()
	var info struct {
		PageInfo
		Next int `json:"next"`
	}
	if err := eval(ctx, pageInfoScript+"("+strconv.Itoa(base)+", "+string(arg)+")", &info); err != nil {
		return PageInfo{}, err
	}
	if info.Error != "" {
		return PageInfo{}, errors.New(info.Error)
	}
	idx.mu.Lock()
	idx.next = max(idx.next, info.Next)
	idx.mu.Unlock()
	return info.PageInfo, nil
}

func hasText(ctx context.Context, eval evalFunc, text string) (bool, error) {
	literal, err := json.Marshal(text)
	if err != nil {
		return false, err
	}
	var has bool
	return has, eval(ctx, fmt.Sprintf(hasTextScript, literal), &has)
}

// clearFieldJS empties the focused field, inside a same-origin frame too.
// Assigning el.value fires no input event, so a framework that owns the field
// keeps its old value; a delete through the editing commands does.
const clearFieldJS = `(() => {
	` + pagescript.Frames + `
	const el = focused();
	if (!el) return;
	if (typeof el.select === 'function') el.select();
	else el.ownerDocument.execCommand('selectAll');
	el.ownerDocument.execCommand('delete');
})()`

// viewMiddleJS is the viewport's middle, where a scroll with no point turns.
const viewMiddleJS = `({x: innerWidth / 2, y: innerHeight / 2})`

// resolveTarget is the point a click on t lands on, by resolveJS.
func resolveTarget(ctx context.Context, eval evalFunc, t Target) (point, error) {
	args, err := json.Marshal([]any{t.Index, t.Selector, t.X, t.Y, t.shotW, t.shotH, shotScale(t.shotW, t.shotH)})
	if err != nil {
		return point{}, err
	}
	var r *resolved
	if err := eval(ctx, resolveJS+"("+string(args[1:len(args)-1])+")", &r); err != nil {
		return point{}, err
	}
	if r == nil {
		return point{}, fmt.Errorf("no element matches that target: the page may have changed since it was read; read it again for fresh indexes")
	}
	if r.Disabled {
		return point{}, fmt.Errorf("the element is disabled: a click on it does nothing; read the page again to see what enables it")
	}
	if r.Covered != "" {
		return point{}, coveredError(r.Covered)
	}
	if r.Resized {
		return point{}, fmt.Errorf("the viewport is %gx%g, and was %dx%d at your last screenshot: the page was resized since; take a new screenshot before clicking at x and y",
			r.W, r.H, t.shotW, t.shotH)
	}
	if r.Outside {
		return point{}, fmt.Errorf("%g,%g is outside the %gx%g viewport: scroll first, or click by index or selector, which scroll the element into view",
			r.X, r.Y, r.W, r.H)
	}
	return r.point, nil
}

// annotation is annotateJS drawing the elements info lists.
func annotation(info PageInfo) (string, error) {
	els, err := json.Marshal(info.Interactive)
	if err != nil {
		return "", err
	}
	return annotateJS + "(" + string(els) + fmt.Sprintf(", %d, %d, %d)", shotMax, labelPx, annotateLinger.Milliseconds()), nil
}

func elementAt(ctx context.Context, eval evalFunc, x, y float64) (api.BrowserElement, error) {
	var el *api.BrowserElement
	if err := eval(ctx, pagescript.ElementAt(x, y), &el); err != nil {
		return api.BrowserElement{}, err
	}
	if el == nil {
		return api.BrowserElement{}, nil
	}
	return *el, nil
}

func locate(ctx context.Context, eval evalFunc, selectors []string, reveal string) ([]api.BrowserRect, error) {
	script, err := pagescript.Locate(selectors, reveal)
	if err != nil {
		return nil, err
	}
	boxes := []api.BrowserRect{}
	return boxes, eval(ctx, script, &boxes)
}

// awaitReady returns once the document is interactive or domSettle has
// passed, whichever comes first.
func awaitReady(ctx context.Context, eval evalFunc) error {
	deadline := time.Now().Add(domSettle)
	for {
		var state string
		if err := eval(ctx, `document.readyState`, &state); err == nil &&
			(state == "interactive" || state == "complete") {
			return nil
		}
		if time.Now().After(deadline) {
			return nil
		}
		if err := sleepCtx(ctx, settlePoll); err != nil {
			return err
		}
	}
}

// settleQuiet waits, up to quietMax, until the fetches begun since have
// landed (inFlight) and the document then goes quietFor without a change
// (quiet). A fetch that change starts is waited for too.
func settleQuiet(ctx context.Context, inFlight func(browserTime) bool, quiet func(context.Context, time.Duration) (bool, error), since browserTime) error {
	deadline := time.Now().Add(quietMax)
	for time.Now().Before(deadline) {
		if inFlight(since) {
			if err := sleepCtx(ctx, settlePoll); err != nil {
				return err
			}
			continue
		}
		still, err := quiet(ctx, time.Until(deadline))
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			// A navigation replaced the document under the observer.
			if err := sleepCtx(ctx, settlePoll); err != nil {
				return err
			}
		case still && !inFlight(since):
			return nil
		}
	}
	return nil
}

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// shotMax is the longest side of the image a screenshot writes. The agent
// reads it as an image, priced by its pixels: a 2000x1626 pane's came to
// about 2,350 tokens, more than three page reads (measured 2026-11-07).
const shotMax = 1280

// shotScale is the image pixels per CSS pixel of a w by h viewport's
// screenshot, which the x and y read off it are divided by.
func shotScale(w, h int) float64 {
	if long := max(w, h); long > shotMax {
		return float64(shotMax) / float64(long)
	}
	return 1
}

// resolved is resolveJS's answer: the point, or a point outside the
// viewport of w by h, or read off a screenshot of another size than w by h,
// or an element that is disabled or covered by another at its click point.
type resolved struct {
	point
	Disabled bool    `json:"disabled"`
	Covered  string  `json:"covered"`
	Outside  bool    `json:"outside"`
	Resized  bool    `json:"resized"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
}

// resolveJS finds a click's point in the viewport. An element out of view,
// which typing into a form scrolls the save button to, is scrolled to the
// middle first: a click at its old box lands outside the page and hits
// nothing. A point given outside the viewport is reported, not clicked, and
// so is one read off a screenshot of another viewport size: the person resized
// the pane, moved the window to another monitor or zoomed the page since, and
// the page laid out again under it. x and y are the image's pixels, scale
// per CSS pixel, and an outside point is reported in them. A selector or an
// index reaches into same-origin frames, as pagescript.Frames does.
const resolveJS = `(function(index, selector, x, y, shotW, shotH, scale) {
  ` + pagescript.Frames + `
  var inView = function(px, py) { return px >= 0 && py >= 0 && px < innerWidth && py < innerHeight; };
  if (typeof x === 'number' && typeof y === 'number') {
    if (shotW > 0 && (shotW !== innerWidth || shotH !== innerHeight)) return {x: x, y: y, resized: true, w: innerWidth, h: innerHeight};
    if (!inView(x / scale, y / scale)) return {x: x, y: y, outside: true, w: Math.round(innerWidth * scale), h: Math.round(innerHeight * scale)};
    return {x: x / scale, y: y / scale};
  }
  var found = null;
  if (selector) found = find(selector);
  else if (typeof index === 'number') {
    var reg = window.__lichIdx;
    found = documents().map(function(d) {
      var e = Array.from(d.doc.querySelectorAll('[data-lich-idx="' + index + '"]')).find(function(e) {
        return reg && reg.of.get(e) === index && e.getClientRects().length > 0;
      });
      return e ? {e: e, frames: d.frames} : null;
    }).find(Boolean) || null;
  }
  if (!found) return null;
  var el = found.e;
  if (el.matches(':disabled') || el.getAttribute('aria-disabled') === 'true') return {disabled: true};
  // An inline element wrapped over lines has a bounding box whose center can be
  // on neither line, so it is clicked on its first non-empty line box instead.
  var box = function() {
    var rs = Array.from(el.getClientRects());
    var b = rs.length > 1 && rs.find(function(b) { return b.width > 0 && b.height > 0; }) || el.getBoundingClientRect();
    var o = offset(found.frames);
    return {left: b.left + o.x, top: b.top + o.y, width: b.width, height: b.height};
  };
  var r = box();
  if (!inView(r.left + r.width / 2, r.top + r.height / 2)) {
    el.scrollIntoView({block: 'center', inline: 'center', behavior: 'instant'});
    r = box();
  }
  var cx = r.left + r.width / 2, cy = r.top + r.height / 2;
  var hit = document.elementFromPoint(cx, cy), hx = cx, hy = cy;
  while (hit && hit !== el && inside(hit)) {
    var c = content(hit);
    hx -= c.x; hy -= c.y;
    hit = inside(hit).elementFromPoint(hx, hy);
  }
  // A label's click reaches its control, which is how a custom checkbox hides
  // the real input under a styled sibling.
  var lbl = hit && hit.closest('label');
  if (hit && hit !== el && !el.contains(hit) && !(lbl && lbl.control === el)) {
    var cls = typeof hit.className === 'string' ? hit.className.trim().split(/\s+/)[0] : '';
    return {x: cx, y: cy, covered: hit.tagName.toLowerCase() + (hit.id ? '#' + hit.id : cls ? '.' + cls : '')};
  }
  return {x: cx, y: cy};
})`

func coveredError(by string) error {
	return fmt.Errorf("the element is covered by <%s> at its click point: dismiss that first, then read the page again", by)
}

// annotateTag names the overlay's host element. A custom tag no page styles,
// its labels in a shadow root the page's CSS does not reach.
const annotateTag = "lich-annotate"

// labelPx is a label's text height in the image's pixels. The image is
// scaled by shotScale, so the CSS size is labelPx divided by it: a fixed CSS
// size came out half as tall on a 2560 px wide pane, and digits under about
// 10 px are where reading them off an image starts to slip.
const labelPx = 12

// annotateLinger removes the overlay from the page itself when the call that
// drew it never could, a dialog opened mid-capture holding the page's
// script: past any capture, short enough that the person's pane loses it.
const annotateLinger = 5 * time.Second

// unannotateWait bounds the removal, which runs also when the call's own
// deadline has passed.
const unannotateWait = 2 * time.Second

// annotateJS draws each listed element's index at its box, from the read
// Info just made, which stamped the indexes a click takes. The host is fixed, takes
// no pointer events and sits above everything, so the page lays out and
// answers the same under it.
const annotateJS = `(function(els, shotMax, labelPx, linger) {
  const scale = Math.min(1, shotMax / Math.max(innerWidth, innerHeight));
  const host = document.createElement('` + annotateTag + `');
  host.style.cssText = 'all:initial;position:fixed;inset:0;pointer-events:none;z-index:2147483647;display:block';
  const root = host.attachShadow({mode: 'closed'});
  const font = labelPx / scale;
  for (const el of els) {
    const l = document.createElement('span');
    l.textContent = String(el.index);
    l.style.cssText = 'position:absolute;box-sizing:border-box;padding:0 ' + (font / 4) + 'px;' +
      'font:bold ' + font + 'px/1.15 monospace;color:#fff;background:#d4145a;border:' + (1 / scale) + 'px solid #fff;' +
      'left:' + Math.max(0, el.rect.x) + 'px;top:' + Math.max(0, el.rect.y) + 'px';
    root.appendChild(l);
  }
  document.documentElement.appendChild(host);
  setTimeout(() => host.remove(), linger);
})`

const unannotateJS = `document.querySelectorAll('` + annotateTag + `').forEach((el) => el.remove())`

// selectionScript reads the selection of a text field, which getSelection
// does not see, else of the document. A password field gives nothing: a
// browser refuses to copy one.
const selectionScript = `(() => {
	const el = document.activeElement;
	if (el && typeof el.selectionStart === 'number' && typeof el.value === 'string') {
		return el.type === 'password' ? '' : el.value.slice(el.selectionStart, el.selectionEnd);
	}
	return String(getSelection());
})()`

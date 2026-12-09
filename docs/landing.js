// The landing page. Its words come from the page's own #strings and data attributes, so every language shares
// this file. The pixel art is lich's own (native/grimoire): the flame, each provider's book and mark.
var strings = JSON.parse(document.getElementById("strings").textContent);
var agents = [
  ["claude", "Claude Code", "claude", "yyyyyy", [13, 8], "#d97757"], ["codex", "Codex", "codex", "yyyyyy", [13, 13], "#6e7bff"],
  ["antigravity", "Antigravity", "agy", "yyyyyy", [13, 11], "#4285f4"], ["opencode", "opencode", "opencode", "nypyyy", [9, 12], ""],
  ["omp", "oh-my-pi", "omp", "nynnyn", [13, 13], ""], ["crush", "Crush", "crush", "nynnnn", [11, 10], "#ff5fd2"],
  ["cursor", "Cursor CLI", "cursor-agent", "nnynpn", [13, 15], ""], ["kiro", "Kiro CLI", "kiro-cli", "yynnpn", [11, 13], "#9046ff"]];
// mark is a provider's pixel mark at 2 css px a pixel: a whole scale keeps its grid sharp.
function mark(a) { return '<svg class="px mk" style="width:' + a[4][0] * 2 + "px;height:" + a[4][1] * 2 + 'px"><use href="media/px/mark-' + a[0] + '.svg#s"/></svg>'; }
var caps = strings.caps;
document.getElementById("shelf").innerHTML = agents.map(function (a) {
  return '<div class="book"><canvas class="tome" data-id="' + a[0] + '"></canvas><div><h3>' + mark(a) + a[1] + "</h3><code>" + a[2] + '</code></div></div>';
}).join("");
// gem draws a cell's mark in pixels, 2 css px each: a check in the agent's color, the check crossed by a block
// sign's band in the waiting amber for "on some systems or plans", or a short dash in the faint gray.
var MARKS = {
  y: [["......#", ".....##", "#...##.", "##.##..", ".###...", "..#...."], "AGENT"],
  p: [["BB......#", ".BB....##", "..BB..##.", "#..BB.#..", "##..BB...", ".###.BB..", "..##..BB.", ".......BB"], "var(--wait)"],
  n: [[".......", ".......", ".#####.", ".......", ".......", "......."], "var(--faint)"]};
function gem(k, ink) {
  var m = MARKS[k], w = m[0][0].length, h = m[0].length, out = "";
  m[0].forEach(function (r, y) { r.split("").forEach(function (c, x) { if (c !== ".") out += '<rect x="' + x + '" y="' + y + '" width="1" height="1"/>'; }); });
  return '<svg viewBox="0 0 ' + w + " " + h + '" shape-rendering="crispEdges" style="width:' + w * 2 + "px;height:" + h * 2 + "px;fill:" + (m[1] === "AGENT" ? ink : m[1]) + '">' + out + "</svg>";
}
document.querySelectorAll(".note .gem").forEach(function (g) { g.innerHTML = gem(g.classList[1], "var(--fg)"); });
var matrix = document.getElementById("matrix");
matrix.innerHTML = "<thead><tr><th></th>" + agents.map(function (a, j) {
  return '<th data-col="' + j + '"><span class="mkbox">' + mark(a) + "</span>" + a[1] + "</th>";
}).join("") + "</tr></thead><tbody>" + caps.map(function (c, i) {
  return "<tr><td>" + c[0] + "<small>" + c[1] + "</small></td>" + agents.map(function (a, j) {
    var k = a[3][i], t = strings.states[k];
    return '<td data-col="' + j + '"><i class="gem" role="img" title="' + t + '" aria-label="' + t + '">' + gem(k, a[5] || "var(--fg)") + "</i></td>";
  }).join("") + "</tr>";
}).join("") + "</tbody><tfoot><tr><td>" + strings.of.replace("{n}", caps.length) + "</td>" + agents.map(function (a, j) {
  var n = a[3].split("").filter(function (k) { return k === "y"; }).length;
  return '<td data-col="' + j + '">' + n + "</td>";
}).join("") + "</tr></tfoot>";
// Pointing at a column lights it, as the flashlight lights a book.
matrix.addEventListener("pointerover", function (e) {
  var cell = e.target.closest("[data-col]"), col = cell ? cell.dataset.col : null;
  matrix.querySelectorAll("[data-col]").forEach(function (x) { x.classList.toggle("on", x.dataset.col === col); });
});
matrix.addEventListener("pointerleave", function () { matrix.querySelectorAll(".on").forEach(function (x) { x.classList.remove("on"); }); });

// A book unseals under the pointer as the Welcome plays it (grimoire.Unseal, 85 ms a frame), then its gem
// burns (grimoire.Flame, 110 ms) until the pointer leaves, and it seals again.
var UNSEAL = 32, FLAME = 6;
// pixelSprite draws frame f of a sheet of fw x fh frames into canvas c at the whole number of device
// pixels per art pixel nearest cssW, as the window scales its pixel art: a fractional scale would
// give each frame a different mix of 2- and 3-pixel columns, and the art would tremble.
function pixelSprite(c, sheet, fw, fh, cols, cssW) {
  var img = new Image(), ready = false, f = 0;
  function size() {
    var dpr = devicePixelRatio || 1, k = Math.max(1, Math.round(cssW * dpr / fw));
    c.width = fw * k; c.height = fh * k;
    c.style.width = c.width / dpr + "px"; c.style.height = c.height / dpr + "px";
  }
  function draw(n) {
    if (n !== undefined) f = n;
    if (!ready) return;
    var x = c.getContext("2d");
    x.imageSmoothingEnabled = false;
    x.clearRect(0, 0, c.width, c.height);
    x.drawImage(img, (f % cols) * fw, Math.floor(f / cols) * fh, fw, fh, 0, 0, c.width, c.height);
  }
  img.onload = function () { ready = true; draw(); };
  size();
  addEventListener("resize", function () { size(); draw(); });
  return { draw: draw, src: function (u) { if (img.src.indexOf(u) < 0) { ready = false; img.src = u; } } };
}
// dark is the scheme the page is in: the menu's choice, else the system's.
function dark() {
  var t = document.documentElement.dataset.theme;
  return t ? t === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
}
var tomes = [];
document.querySelectorAll(".book").forEach(function (b) {
  var id = b.querySelector(".tome").dataset.id, sp = pixelSprite(b.querySelector(".tome"), null, 34, 46, 38, 68), timer = null, f = 0;
  sp.theme = function () { sp.src("media/books/" + id + (dark() ? "-dark" : "-light") + ".png"); };
  sp.theme(); tomes.push(sp);
  function step() {
    if (f < UNSEAL - 1) { f++; sp.draw(f); timer = setTimeout(step, 85); return; }
    f = f < UNSEAL ? UNSEAL : UNSEAL + (f - UNSEAL + 1) % FLAME; sp.draw(f); timer = setTimeout(step, 110);
  }
  b.addEventListener("pointerenter", function () { clearTimeout(timer); if (matchMedia("(prefers-reduced-motion: reduce)").matches) { f = UNSEAL; sp.draw(f); return; } step(); });
  b.addEventListener("pointerleave", function () { clearTimeout(timer); f = 0; sp.draw(0); });
});
document.querySelectorAll(".lamp").forEach(function (sh) {
  sh.addEventListener("pointermove", function (e) { var r = sh.getBoundingClientRect(); sh.style.setProperty("--x", e.clientX - r.left + "px"); sh.style.setProperty("--y", e.clientY - r.top + "px"); sh.classList.add("lit"); });
  sh.addEventListener("pointerleave", function () { sh.classList.remove("lit"); });
});

// A recording plays from its start each time its tab opens, and the tour moves on when it ends; a still holds
// for its own time. A click stops the tour on the tab clicked, and its recording then loops.
// Each tab names its recording (data-shot) and its caption (data-cap); a still holds for its data-ms.
var STILL = "webp";
var seg = document.getElementById("seg"), tabs = [].slice.call(seg.querySelectorAll("button")), stage = document.getElementById("stage"), cur = 0, timer = null, shown = 0;
function look() { return dark() ? "dark" : "light"; }
function bar(t, ms) { t.style.setProperty("--dur", ms + "ms"); void t.offsetWidth; t.classList.add("run"); }
function next() { show((cur + 1) % tabs.length, true); }
function show(i, play) {
  cur = i;
  var t = tabs[i], ms = +t.dataset.ms, cap = t.dataset.cap, mine = ++shown, base = "media/window/" + t.dataset.shot + "-" + look();
  tabs.forEach(function (x) { x.setAttribute("aria-selected", x === t); x.classList.remove("run"); });
  document.getElementById("cap").textContent = cap;
  clearTimeout(timer);
  if (ms) {
    var img = new Image(2880, 1800);
    img.alt = cap;
    img.onload = function () { if (mine !== shown) return; stage.querySelectorAll("video").forEach(function (o) { o.removeAttribute("src"); o.load(); }); stage.replaceChildren(img); if (play) { bar(t, ms); timer = setTimeout(next, ms); } };
    img.src = base + "." + STILL;
    return;
  }
  // The video goes on the page before it loads: WebKit does not advance one that started off the page. WebM
  // first, since lich's own browser stalls on H.264; the MP4 is for a browser without VP9.
  var v = document.createElement("video");
  v.muted = true; v.playsInline = true; v.autoplay = true; v.loop = !play;
  v.setAttribute("muted", ""); v.setAttribute("playsinline", "");
  v.setAttribute("aria-label", cap);
  // A video left behind keeps its connection open until it is emptied; a few of those starve the next one.
  stage.querySelectorAll("video").forEach(function (o) { o.removeAttribute("src"); o.load(); });
  stage.replaceChildren(v);
  v.src = base + (v.canPlayType('video/webm; codecs="vp9"') ? ".webm" : ".mp4");
  if (play) {
    v.onloadedmetadata = function () { if (mine === shown) bar(t, v.duration * 1000); };
    v.onended = function () { if (mine === shown) next(); };
  }
}
var reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
if (!reduce) seg.classList.add("auto");
tabs.forEach(function (t, i) { t.onclick = function () { seg.classList.remove("auto"); show(i, false); }; });
show(0, false);
if (!reduce) new IntersectionObserver(function (e, o) { if (e[0].isIntersecting) { o.disconnect(); show(0, true); } }, { threshold: .4 }).observe(stage);

function pickOS(os) {
  document.querySelectorAll(".tabs button").forEach(function (x) { x.setAttribute("aria-selected", x.dataset.os === os); });
  document.querySelectorAll(".os").forEach(function (o) { o.hidden = o.dataset.os !== os; });
}
document.querySelectorAll(".tabs button").forEach(function (b) { b.onclick = function () { pickOS(b.dataset.os); }; });

document.querySelectorAll(".copy").forEach(function (b) {
  b.onclick = function () {
    navigator.clipboard.writeText(b.previousElementSibling.lastChild.textContent.trim()).then(function () {
      b.classList.add("done");
      setTimeout(function () { b.classList.remove("done"); }, 1500);
    });
  };
});
document.addEventListener("themechange", function () {
  tomes.forEach(function (t) { t.theme(); });
  show(cur, seg.classList.contains("auto"));
});
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function () { document.dispatchEvent(new Event("themechange")); });

// The flame plays the window's own sheet: 32 frames of 56x84 on 8 columns, 70 ms each (grimoire/logo.go).
(function () {
  var sp = pixelSprite(document.getElementById("flame"), null, 56, 84, 8, 224), i = 0;
  sp.src("media/px/flame-sheet.png");
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  // Frames by requestAnimationFrame, and none while the flame is off screen: a timer repainting the canvas
  // starved lich's own browser of the video under it.
  var seen = true, last = 0;
  new IntersectionObserver(function (e) { seen = e[0].isIntersecting; if (seen) requestAnimationFrame(tick); }).observe(document.getElementById("flame"));
  function tick(now) {
    if (!seen) return;
    if (now - last >= 70) { last = now; i = (i + 1) % 32; sp.draw(i); }
    requestAnimationFrame(tick);
  }
})();
(function () {
  var h = document.getElementById("hero");
  h.addEventListener("pointermove", function (e) { var r = h.getBoundingClientRect(); h.style.setProperty("--mx", e.clientX - r.left + 28 + "px"); h.style.setProperty("--my", e.clientY - r.top + "px"); });
  h.addEventListener("pointerleave", function () { h.style.removeProperty("--mx"); });
})();

// The latest release: its version beside the licence, and each download straight to its file.
var latest = fetch("https://api.github.com/repos/lichdotdev/lich/releases/latest")
  .then(function (r) { return r.ok ? r.json() : null; })
  .catch(function () { return null; });
latest.then(function (release) {
  if (!release) return;
  var v = document.getElementById("version");
  v.textContent = release.tag_name + " · ";
  v.hidden = false;
  document.querySelectorAll("[data-asset]").forEach(function (a) {
    var pattern = new RegExp(a.getAttribute("data-asset"));
    var file = release.assets.filter(function (x) { return pattern.test(x.name); })[0];
    if (file) a.href = file.browser_download_url;
  });
});

// The download button names the visitor's system and opens its install tab. Linux has no single file to hand
// over (.deb, .rpm or .pkg.tar.zst depends on the distribution), so it stays on the section; a Mac reports its
// CPU only to Chromium, and the rest get Apple Silicon.
(function () {
  var ua = navigator.userAgentData && navigator.userAgentData.platform || navigator.userAgent || "";
  if (/android|iphone|ipad/i.test(ua)) return;
  var os = /win/i.test(ua) ? ["Windows", "windows"] : /mac/i.test(ua) ? ["macOS", "macos"] : /linux|x11/i.test(ua) ? ["Linux", "linux"] : null;
  if (!os) return;
  var a = document.getElementById("download");
  a.textContent = strings.downloadFor.replace("{os}", os[0]);
  pickOS(os[1]);
  var arch = os[1] === "macos" && navigator.userAgentData && navigator.userAgentData.getHighEntropyValues
    ? navigator.userAgentData.getHighEntropyValues(["architecture"]).then(function (v) { return v.architecture; })
    : Promise.resolve("");
  var asset = { windows: function () { return /windows-amd64-setup\.exe$/; },
                macos: function (cpu) { return cpu === "x86" ? /darwin-amd64\.zip$/ : /darwin-arm64\.zip$/; } }[os[1]];
  if (!asset) return;
  Promise.all([latest, arch]).then(function (got) {
    var pattern = asset(got[1]);
    var file = got[0] && got[0].assets.filter(function (x) { return pattern.test(x.name); })[0];
    if (file) a.href = file.browser_download_url;
  });
})();

// The extensions lich's catalog lists, the most starred first, read from the same catalog.json the extension page
// renders (extension.Catalog), so a newly listed one shows here without editing this page. Each opens its details
// there. In another language an entry's own name and description are used when it has them.
(function () {
  var list = document.getElementById("xlist"), more = document.querySelector(".xmore a");
  var locale = document.documentElement.lang.toLowerCase(), SHOWN = 3;
  var LUCIDE = "https://cdn.jsdelivr.net/npm/lucide-static@0.460.0/icons/";
  function escape(t) { return String(t).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"); }
  function own(e) { for (var tag in e.translations || {}) if (tag.toLowerCase() === locale) return e.translations[tag]; return {}; }
  function tile(e) {
    if (e.icon) return '<img src="' + escape(e.icon) + '" alt="" />';
    if (e.glyph && e.glyph.indexOf(":") < 0) return '<i class="xc-glyph" style="--g: url(\'' + LUCIDE + escape(e.glyph) + '.svg\')"></i>';
    return "<b>" + escape(e.name.charAt(0)) + "</b>";
  }
  fetch("https://raw.githubusercontent.com/lichdotdev/extensions/main/catalog.json")
    .then(function (r) { if (!r.ok) throw new Error(r.status); return r.json(); })
    .then(function (c) {
      list.innerHTML = c.extensions.slice().sort(function (a, b) { return b.stars - a.stars || b.released.localeCompare(a.released); })
        .slice(0, SHOWN).map(function (e) {
          var t = own(e);
          return '<a class="xrow" href="' + more.getAttribute("href") + "#" + escape(e.id) + '"><span class="xt">' + tile(e) + "</span><span class=\"xb\"><b>" +
            escape(t.name || e.name) + "</b><small>" + escape(e.publisher) + "</small><span>" + escape(t.description || e.description) + "</span></span>" +
            '<span class="xs">★ ' + e.stars + "</span></a>";
        }).join("");
    })
    .catch(function () { list.remove(); });
})();


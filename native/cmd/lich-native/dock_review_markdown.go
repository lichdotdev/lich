package main

// A Markdown card's preview: the file's new version rendered as the Pulls
// screen renders a pull request's body, in place of its diff.

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var icMarkdownPreview = icons.Lucide("book-open")

// markdownPreview is a card's preview state: the working tree's read of the
// file and its rendered blocks.
type markdownPreview struct {
	read     remote[string]
	rendered markdown.Cache
}

// previewsMarkdown reports whether the card offers its file rendered: a
// Markdown file with a new version.
func (c *fileCard) previewsMarkdown() bool {
	return !c.git.binary && c.git.status != statusDeleted && isMarkdown(c.git.path)
}

func isMarkdown(path string) bool {
	switch extname(path) {
	case "md", "markdown":
		return true
	}
	return false
}

// addedText is an added file's content: its patch's lines without their "+",
// git's "\ No newline at end of file" left out.
func addedText(f patchFile) string {
	var b strings.Builder
	for _, h := range f.hunks {
		for _, l := range h.lines {
			if strings.HasPrefix(l, "+") {
				b.WriteString(l[1:] + "\n")
			}
		}
	}
	return b.String()
}

func (c *fileCard) previewToggle(gtx C, th *ui.Theme, p *reviewPanel) D {
	label := i18n.T("common.action.previewMarkdown")
	if c.previewing {
		label = i18n.T("diff.fileDiff.showDiff")
	}
	return th.IconAction(p.root, &c.preview, icMarkdownPreview, label, c.previewing).Layout(gtx)
}

// markdownBody is the preview, px-9 like the lines a body without a diff
// shows.
func (c *fileCard) markdownBody(gtx C, p *reviewPanel) D {
	if c.md == nil {
		c.md = &markdownPreview{rendered: markdown.Cache{}}
		c.md.read.invalidate = p.invalidate
	}
	src, loading, err := c.markdownSource(p)
	switch {
	case err != nil:
		return p.th.BodyLine(backend.ErrorText(err)).Layout(gtx)
	case loading:
		return p.th.BodyLine(i18n.T("diff.binaryPreview.loading")).Layout(gtx)
	}
	inset := layout.Inset{Left: ui.Space(9), Right: ui.Space(9), Top: ui.Space(3), Bottom: ui.Space(4)}
	window := markdown.ViewportWindow(-(p.itemTop(p.laying) + c.headerHeight + gtx.Dp(inset.Top)), p.viewport)
	return inset.Layout(gtx, func(gtx C) D {
		return c.md.rendered.LayoutDocumentWindow(gtx, p.th, c.git.path, src, func(url string) { openLink(p.client, p.notify, url) }, window)
	})
}

// markdownSource is the file's new version: an added file's patch, the
// working tree's file, or a pull request's at its head, read again when the
// index line names a new blob.
func (c *fileCard) markdownSource(p *reviewPanel) (src string, loading bool, err error) {
	if c.git.status == statusAdded {
		return addedText(c.git), false, nil
	}
	client, checkout, rel := p.client, p.checkout, c.git.path
	ref := ""
	if p.pr != nil {
		ref = p.pr.head
	}
	key := strings.Join([]string{checkout, rel, ref, c.git.blobs}, "\x00")
	c.md.read.want(key, checkout, func(ctx context.Context) (string, error) {
		if ref == "" {
			return client.For(checkout).ReadFile(ctx, checkout, rel)
		}
		return client.For(checkout).ReadFileAt(ctx, checkout, rel, ref)
	})
	return c.md.read.get()
}

// openLink sends a link clicked in a Markdown preview to the browser.
func openLink(client *backend.Client, notify func(ui.Toast), url string) {
	go func() {
		if err := client.OpenExternal(context.Background(), url); err != nil {
			notify(openLinkFailure(url, err))
		}
	}()
}

func openLinkFailure(url string, err error) ui.Toast {
	return ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.binaryState.openFailed", i18n.Args{"name": url}), Description: backend.ErrorText(err)}
}

func routeChatLink(session, url string, openBrowser func(session, url string), openExternal func(url string)) {
	if filepath.IsAbs(url) {
		openBrowser(session, url)
		return
	}
	openExternal(url)
}

func openChatBrowserURL(ctx context.Context, session, url string, open func(context.Context, string, string) error, notify func(ui.Toast)) error {
	err := open(ctx, session, url)
	if err != nil {
		notify(openLinkFailure(url, err))
	}
	return err
}

// openChatLink sends an absolute local link through the session's preview
// browser, which serves checkout files and artifacts over HTTP.
func (u *window) openChatLink(session string, notify func(ui.Toast), url string) {
	routeChatLink(session, url, func(session, url string) {
		u.sendBrowser(session, "open link", func(ctx context.Context) error {
			return openChatBrowserURL(ctx, session, url, u.client.For(session).OpenBrowserURL, notify)
		})
		u.openBrowser(session)
	}, func(url string) { openLink(u.client, notify, url) })
}

// extname is a path's lowercased extension without the dot, "" for none or
// a dotfile.
func extname(p string) string {
	base := path.Base(p)
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 {
		return ""
	}
	return strings.ToLower(base[dot+1:])
}

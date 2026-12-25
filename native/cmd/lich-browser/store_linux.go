package main

/*
#include <stdlib.h>
#include "browser.h"
*/
import "C"

import (
	"cmp"
	"errors"
	"runtime/cgo"
	"slices"
	"unsafe"

	"github.com/lichdotdev/lich/browserwire"
)

// A page opens on a store when the backend names one: a directory that keeps
// the cookies and storage of every page on it. WebKit fixes what a view is
// in at its birth, so a page moves between stores by having its tabs made
// again.

var errNotBlank = errors.New("the page was not blanked")

func init() {
	handlers[browserwire.Open] = later((*browser).openKept)
	handlers[browserwire.Blank] = later((*browser).blank)
	handlers[browserwire.Restore] = later((*browser).restore)
}

func (b *browser) openKept(o browserwire.OpenParams, done func(any, error)) {
	url := cmp.Or(o.URL, blankPage)
	if o.Store != "" {
		o.URL = blankPage
	}
	if _, err := b.open(o); err != nil {
		done(nil, err)
		return
	}
	if o.Store == "" {
		done(browserwire.KeptResult{}, nil)
		return
	}
	b.move(b.pages[o.Page], o.Store, []shownTab{{url: url, front: true}}, done)
}

// blank takes every page off o.Store: the backend's have every tab put on a
// blank one that keeps nothing, and remember what they showed.
func (b *browser) blank(o browserwire.BlankParams, done func(any, error)) {
	dir := C.CString(o.Store)
	held := C.lich_store_hold(dir)
	C.free(unsafe.Pointer(dir))
	for id, p := range b.pages {
		if !slices.Contains(o.Pages, id) {
			if p.store == o.Store {
				b.close(browserwire.PageParams{Page: id})
			}
			continue
		}
		if p.blanked == nil {
			for _, t := range p.tabs {
				p.blanked = append(p.blanked, shownTab{url: C.GoString(C.lich_tab_uri(t.c)), front: t == p.front})
			}
		}
		b.remake(p, "", p.blanked)
	}
	C.lich_store_clear(held, C.uintptr_t(cgo.NewHandle(func() { done(nil, nil) })))
}

// restore has a blanked page show again what it did, on o.Store.
func (b *browser) restore(o browserwire.RestoreParams, done func(any, error)) {
	p, err := b.page(o.Page)
	if err != nil {
		done(nil, err)
		return
	}
	if p.blanked == nil {
		done(nil, errNotBlank)
		return
	}
	b.move(p, o.Store, p.blanked, done)
}

// move remakes p's tabs on store, loads shown in them once the store has its
// cookies back, and answers whether the page is on it.
func (b *browser) move(p *page, store string, shown []shownTab, done func(any, error)) {
	b.remake(p, store, shown)
	id, moves := p.id, p.moves
	C.lich_page_when_ready(p.c, C.uintptr_t(cgo.NewHandle(func() {
		if b.pages[id] != p {
			done(nil, errors.New("the page closed before its store was ready"))
			return
		}
		if p.moves != moves {
			done(nil, errors.New("the page was blanked again before its store was ready"))
			return
		}
		p.blanked = nil
		for i, s := range shown {
			if i < len(p.tabs) && s.url != blankPage {
				p.tabs[i].navigate(s.url)
			}
		}
		done(browserwire.KeptResult{Kept: p.store != ""}, nil)
	})))
}

// remake replaces p's tabs with blank ones on store, as many as shown has
// and the same one in front.
func (b *browser) remake(p *page, store string, shown []shownTab) {
	b.settle(p)
	old := p.tabs
	for _, t := range old {
		b.closeDevtools(t)
	}
	dir := C.CString(store)
	from := C.lich_page_move(p.c, dir)
	C.free(unsafe.Pointer(dir))
	p.moves++
	p.store = ""
	if C.lich_page_kept(p.c) != 0 {
		p.store = store
	}
	p.tabs = nil
	for range shown {
		b.addTab(p, blankPage)
	}
	for i, s := range shown {
		if s.front {
			p.front = p.tabs[i]
		}
	}
	p.showFront()
	for _, t := range old {
		b.dropTab(t)
	}
	C.lich_page_moved(from)
	b.sendTabs(p)
}

//export lichStoreReady
func lichStoreReady(handle C.uintptr_t) {
	h := cgo.Handle(handle)
	ready := h.Value().(func())
	h.Delete()
	ready()
}

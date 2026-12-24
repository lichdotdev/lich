package main

/*
#include "browser.h"
*/
import "C"

import (
	"encoding/json"

	"github.com/lichdotdev/lich/browserwire"
)

func rests() bool { return true }

func init() { handlers[browserwire.Rest] = now((*browser).rest) }

// rest has WebKit run p's tabs as ones nobody sees, until wake.
func (b *browser) rest(o browserwire.PageParams) (any, error) {
	p, err := b.page(o.Page)
	if err != nil {
		return nil, err
	}
	p.resting = true
	p.inSight(0)
	return nil, nil
}

// wake puts a resting page back in sight before req acts on it.
func (b *browser) wake(req browserwire.Request) {
	if req.Method == browserwire.Rest || len(req.Params) == 0 {
		return
	}
	var of browserwire.PageParams
	if json.Unmarshal(req.Params, &of) != nil {
		// The request's own handler answers for its params.
		return
	}
	if p := b.pages[of.Page]; p != nil && p.resting {
		p.resting = false
		p.inSight(1)
	}
}

func (p *page) inSight(on C.int) {
	for _, t := range p.tabs {
		C.lich_tab_in_sight(t.c, on)
		if t.devtools != nil {
			C.lich_tab_in_sight(t.devtools.c, on)
		}
	}
}

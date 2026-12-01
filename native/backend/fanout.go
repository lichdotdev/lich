package backend

import (
	"context"
	"log"
	"maps"
	"slices"
)

// part is the keys of one backend, in the order they were given.
type part struct {
	client *Client
	keys   []string
}

// split groups keys by the backend each belongs to, in the order the backends
// first appear. With no key of a server it is c with keys as they are.
func (c *Client) split(keys []string) []part {
	if !slices.ContainsFunc(keys, func(k string) bool { return ServerOf(k) != "" }) {
		return []part{{c, keys}}
	}
	var parts []part
	for _, k := range keys {
		owner := c.For(k)
		i := slices.IndexFunc(parts, func(p part) bool { return p.client == owner })
		if i < 0 {
			parts, i = append(parts, part{client: owner}), len(parts)
		}
		parts[i].keys = append(parts[i].keys, k)
	}
	return parts
}

// backends is every backend of c's window: the local one, then each server it
// holds by id.
func (c *Client) backends() []*Client {
	if c.servers == nil {
		return []*Client{c}
	}
	c.servers.mu.Lock()
	defer c.servers.mu.Unlock()
	all := []*Client{c.servers.local}
	for _, id := range slices.Sorted(maps.Keys(c.servers.byID)) {
		all = append(all, c.servers.byID[id])
	}
	return all
}

// gather asks every backend of c's window and joins the answers, the local
// backend's first. A server that fails is left out and logged: one that is
// reconnecting must not empty what the others list.
func gather[T any](ctx context.Context, c *Client, ask func(*Client) ([]T, error)) ([]T, error) {
	var all []T
	for _, b := range c.backends() {
		got, err := ask(b)
		if err != nil && b.server == "" {
			return nil, err
		}
		if err != nil {
			log.Printf("lich server %s: %v", b.server, err)
			continue
		}
		all = append(all, got...)
	}
	return all, nil
}

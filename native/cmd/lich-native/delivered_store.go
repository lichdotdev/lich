package main

import (
	"context"
	"slices"
	"sync"

	"github.com/lichdotdev/lich/native/backend"
)

// deliveryStore is every channel's merged pull requests
// (api.ChannelDeliveriesEvent), the newest merge of each backend first.
type deliveryStore struct {
	mu   sync.Mutex
	list []backend.ChannelDelivery
}

func (s *deliveryStore) set(server string, list []backend.ChannelDelivery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = fromServer(s.list, server, list, func(d backend.ChannelDelivery) string { return d.ChannelID })
}

func (s *deliveryStore) load(ctx context.Context, client *backend.Client) error {
	list, err := client.ChannelDeliveries(ctx)
	if err != nil {
		return err
	}
	s.set(client.Server(), list)
	return nil
}

func (s *deliveryStore) of(channel string) []backend.ChannelDelivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.list), func(d backend.ChannelDelivery) bool { return d.ChannelID != channel })
}

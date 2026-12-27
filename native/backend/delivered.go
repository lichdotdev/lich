package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type ChannelDelivery = api.ChannelDelivery

// ChannelDeliveries is every merged pull request the channels keep, the newest
// merge first.
func (c *Client) ChannelDeliveries(ctx context.Context) ([]ChannelDelivery, error) {
	return callMethod(ctx, c, api.ProjectChannelDeliveries, api.None{})
}

package api

var (
	ProjectChannelDeliveries = define[None, []ChannelDelivery]("project.ChannelDeliveries")

	// ChannelDeliveriesEvent carries every delivery of every channel, the
	// newest merge first.
	ChannelDeliveriesEvent = defineEvent[[]ChannelDelivery]("channel-deliveries")
)

// ChannelDelivery is a merged pull request of a session a member opened from
// ChannelID, kept after the session closes.
type ChannelDelivery struct {
	ChannelID string `json:"channelId"`
	Forge     string `json:"forge"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Base      string `json:"base"`
	// Here is a pull request of the project's own repository.
	Here bool `json:"here"`
	// MemberID and MemberLabel name the member as it was when it was recorded.
	MemberID     string `json:"memberId"`
	MemberLabel  string `json:"memberLabel"`
	SessionID    string `json:"sessionId"`
	SessionTitle string `json:"sessionTitle"`
	// MergedAt is in Unix milliseconds.
	MergedAt int64 `json:"mergedAt"`
}

package main

import (
	"slices"

	"github.com/lichdotdev/lich/api"
)

// workedSlack is the second At and Seconds lose to being cut to whole
// seconds, and workedFinalLag how long after its worked line a turn's final
// message is posted (internal/bots observeWake posts one right after the other).
const (
	workedSlack    = 1
	workedFinalLag = 2
)

// workedOn is, by message id, the worked line of the turn that message ends:
// the line stands in the message's head instead of on its own.
func workedOn(msgs []api.ChannelMessage) map[int64]*api.ChannelMessage {
	out := map[int64]*api.ChannelMessage{}
	for i, w := range msgs {
		if w.Kind != api.MessageWorked {
			continue
		}
		id, ok := turnPost(msgs[:i], w)
		if !ok {
			id, ok = finalPost(msgs[i+1:], w)
		}
		if _, taken := out[id]; ok && !taken {
			out[id] = &msgs[i]
		}
	}
	return out
}

// turnPost is w's author's last message inside the turn w times.
func turnPost(before []api.ChannelMessage, w api.ChannelMessage) (int64, bool) {
	for _, m := range slices.Backward(before) {
		if m.Author != w.Author || m.Kind == api.MessageJoined || m.Kind == api.MessageLeft {
			continue
		}
		return m.ID, said(m) && m.At >= w.At-w.Seconds-workedSlack && m.At <= w.At
	}
	return 0, false
}

// finalPost is the message posted for a turn that posted none itself.
func finalPost(after []api.ChannelMessage, w api.ChannelMessage) (int64, bool) {
	for _, m := range after {
		if m.Author == w.Author && (said(m) || m.Kind == api.MessageWorked) {
			return m.ID, said(m) && m.At-w.At <= workedFinalLag
		}
	}
	return 0, false
}

// said is whether m is someone's words, not a line about the channel.
func said(m api.ChannelMessage) bool {
	return m.Kind == api.MessagePost || m.Kind == api.MessageHandoff
}

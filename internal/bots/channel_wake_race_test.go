package bots

import (
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// The two pauses order a turn's end around its wake's delivery. They have to be
// sleeps: a channel would order the two goroutines for the race detector too,
// and hide what it is there to see.
const (
	deliveryTail = 100 * time.Millisecond
	turnTail     = 2 * deliveryTail
)

type earlyTurnRelay struct {
	Relay
	end func(seat string)
}

func (e earlyTurnRelay) Deliver(seat, text string, files []api.DropAttachment) error {
	err := e.Relay.Deliver(seat, text, files)
	e.end(seat)
	time.Sleep(deliveryTail)
	return err
}

type slowTurnTerminal struct{ Terminal }

func (s slowTurnTerminal) TurnWasStopped(id string) bool {
	time.Sleep(turnTail)
	return s.Terminal.TurnWasStopped(id)
}

// A turn can end while the delivery that started it is still marking its wake
// sent. Only -race fails this one.
func TestTurnEndingDuringItsDeliveryDoesNotRace(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus")
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			var turns sync.WaitGroup
			var once sync.Once
			ended := make(chan struct{})
			r.relay = earlyTurnRelay{Relay: r.relay, end: func(seat string) {
				once.Do(func() {
					turns.Go(func() { r.turn(seat, "", stateDone) })
					close(ended)
				})
			}}
			r.term = slowTurnTerminal{r.term}
			r.post(t, c, "@ada status?")
			<-ended
			turns.Wait()
			r.delivering.Wait()
		})
	}
}

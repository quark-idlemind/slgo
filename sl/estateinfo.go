package sl

// Which estate a region belongs to, in words.
//
// RegionInfo gives an estate's number and nothing gives its name but
// the reply to EstateCovenantRequest, which any avatar may ask for.
// Why: doc/simstats.md#the-estate-by-name-estatecovenantreply

import (
	"context"
	"fmt"
	"time"

	"github.com/quark-idlemind/slgo/msg"
)

// DefaultEstateTimeout bounds the wait when the caller's context does
// not.
//
// The value is not promised and may change in any release: refer to it by name.
const DefaultEstateTimeout = 5 * time.Second

// Estate is what an EstateCovenantReply says about the estate the
// avatar's region is in.
type Estate struct {
	Name  string
	Owner msg.UUID

	// Covenant is the notecard asset holding the covenant, zero when the
	// estate has none, and CovenantChanged when it was last set, zero
	// when the reply does not say.
	Covenant        msg.UUID
	CovenantChanged time.Time
}

// Estate asks the region which estate it is part of.
//
// The wait ends with ctx or after DefaultEstateTimeout, and a timeout
// wraps ErrTimeout.
func (w *Session) Estate(ctx context.Context) (*Estate, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultEstateTimeout)
	defer cancel()

	give, err := w.borrow(&w.estateWatch, []string{"EstateCovenantReply"},
		"sl: Estate: cannot listen for the reply")
	if err != nil {
		return nil, err
	}
	defer give()

	got := make(chan *Estate, 1)
	w.mu.Lock()
	if w.estateFns == nil {
		w.estateFns = map[chan *Estate]bool{}
	}
	w.estateFns[got] = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.estateFns, got)
		w.mu.Unlock()
	}()

	m := &msg.EstateCovenantRequest{}
	m.AgentData.AgentID, m.AgentData.SessionID = w.agentBlock()
	if err := w.Send(ctx, m); err != nil {
		return nil, err
	}

	select {
	case e := <-got:
		return e, nil
	case <-ctx.Done():
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("sl: Estate: no EstateCovenantReply: %w", ErrTimeout)
		}
		return nil, ctx.Err()
	case <-w.b.Done():
		return nil, fmt.Errorf("sl: Estate: the session ended")
	}
}

// estateReply hands one reply to whoever asked.
func (w *Session) estateReply(m *msg.EstateCovenantReply) {
	e := Estate{
		Name:     trimNul(m.Data.EstateName),
		Owner:    m.Data.EstateOwnerID,
		Covenant: m.Data.CovenantID,
	}
	if m.Data.CovenantTimestamp != 0 {
		e.CovenantChanged = time.Unix(int64(m.Data.CovenantTimestamp), 0)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for ch := range w.estateFns {
		each := e
		select {
		case ch <- &each:
		default:
		}
	}
}

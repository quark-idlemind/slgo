package sl

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/quark-idlemind/slgo/msg"
)

func TestEstateAsksAndBorrowsTheReply(t *testing.T) {
	w, f := newFakeSession(t)
	f.onSend = func(m msg.Message) {
		req, ok := m.(*msg.EstateCovenantRequest)
		if !ok {
			return
		}
		if req.AgentData.AgentID != w.me || req.AgentData.SessionID != w.Session() {
			t.Error("the request did not carry this agent and session")
		}
		if !f.Watching("EstateCovenantReply") {
			t.Error("the request went out before the reply was watched")
		}
		r := &msg.EstateCovenantReply{}
		r.Data.EstateName = []byte("Example Estate\x00")
		r.Data.EstateOwnerID = w.me
		r.Data.CovenantTimestamp = 1000
		f.Relay(t, r)
	}
	e, err := w.Estate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if e.Name != "Example Estate" || e.Owner != w.me || !e.Covenant.IsZero() || e.CovenantChanged.Unix() != 1000 {
		t.Errorf("got %+v", e)
	}
	if f.Watching("EstateCovenantReply") || len(w.estateFns) != 0 {
		t.Error("the reply is still waited for after the call")
	}
}

func TestEstateWithNoReplyTimesOutWrappingErrTimeout(t *testing.T) {
	w, _ := newFakeSession(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := w.Estate(ctx); !errors.Is(err, ErrTimeout) {
		t.Errorf("err = %v, want ErrTimeout", err)
	}
}

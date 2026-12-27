package app

// When the provider subscription ends, for the grown-ups to renew it in time.

import (
	"context"
	"time"

	"github.com/Exploitacious/tallylamp/internal/upstream"
)

const (
	endsAgain = 6 * time.Hour    // how often the provider is asked when the subscription ends
	endsSoon  = 15 * time.Minute // and after it did not answer
)

// billed is the login whose account says when the subscription ends; nil when none is known to.
// The provider's own always does. The engine's does only when the engine is not Dispatcharr,
// which tells every client that its subscription ends 90 days from now.
func (c *connection) billed() *upstream.Client {
	switch {
	case c.payer != nil:
		return c.payer
	case c.plain.Load():
		return c.own
	}
	return nil
}

// checkEnds asks when it is time to. It is a question about the account, not a stream. What was
// last said stands while there is no answer.
func (c *connection) checkEnds(ctx context.Context, now time.Time) error {
	client := c.billed()
	if client == nil || now.Before(c.endsDue) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	a, err := client.Account(ctx)
	if err != nil {
		c.endsDue = now.Add(endsSoon)
		return err
	}
	c.endsDue = now.Add(endsAgain)
	ends := int64(0)
	if !a.Expires.IsZero() {
		ends = a.Expires.Unix()
	}
	c.ends.Store(ends)
	c.allowed.Store(int32(a.MaxConnections))
	return nil
}

// askEnds keeps up with the provider about when the subscription ends.
func (r *engineRoom) askEnds(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		if c := r.now.Load(); c != nil {
			if err := c.checkEnds(ctx, time.Now()); err != nil && ctx.Err() == nil {
				r.log.Debug("the provider did not say when the subscription ends; it is asked again", "err", err)
			}
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

// SubscriptionEnds is when the provider says the subscription does; zero when nobody has said.
func (p *Playback) SubscriptionEnds() time.Time {
	if c := p.room.now.Load(); c != nil {
		if t := c.ends.Load(); t != 0 {
			return time.Unix(t, 0)
		}
	}
	return time.Time{}
}

// SubscriptionConnections is how many connections the provider's own account says the subscription
// allows; zero when nobody has said.
func (p *Playback) SubscriptionConnections() int {
	if c := p.room.now.Load(); c != nil {
		return int(c.allowed.Load())
	}
	return 0
}

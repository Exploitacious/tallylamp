package dispatcharr

import (
	"context"
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// TVReady reports whether Dispatcharr ends a stream of ours, opened as this Xtream
// user, the moment the TV app that signs in as the same user wants something else.
// problem is a sentence about the first setting that is not right, "" when all are.
// Which settings and why is docs/DISPATCHARR.md; deploy/dispatcharr-lab/tv.py
// measures it. An error means unknown, which is not ready.
func (e *Engine) TVReady(ctx context.Context, user string) (problem string, err error) {
	const op = "dispatcharr: user limits"
	// The list carries passwords and keys; only these fields are read.
	var users []struct {
		Name  flex.String `json:"username"`
		Limit flex.Int    `json:"stream_limit"`
	}
	if err := e.call(ctx, op, http.MethodGet, "/api/accounts/users/", nil, &users); err != nil {
		return "", err
	}
	found := false
	for _, u := range users {
		if string(u.Name) != user {
			continue
		}
		if found = true; u.Limit != 1 {
			return "Set the Stream Limit of the TV app's user to 1 in Dispatcharr.", nil
		}
	}
	if !found {
		return "Dispatcharr has no user with the TV app's username.", nil
	}
	var settings []struct {
		Key   flex.String `json:"key"`
		Value flex.Object[struct {
			Terminate *flex.Bool `json:"terminate_on_limit_exceeded"`
			Oldest    *flex.Bool `json:"terminate_oldest"`
			Ignore    *flex.Bool `json:"ignore_same_channel_connections"`
		}] `json:"value"`
	}
	if err := e.call(ctx, op, http.MethodGet, "/api/core/settings/", nil, &settings); err != nil {
		return "", err
	}
	if len(settings) == 0 {
		return "", &neterr.Error{Op: op, Why: "no settings in the answer", Kind: model.ErrUnavailable}
	}
	// What Dispatcharr assumes until somebody saves that page.
	terminate, oldest, ignore := true, true, false
	for _, s := range settings {
		if s.Key != "user_limit_settings" || !s.Value.OK {
			continue
		}
		for _, x := range []struct {
			from *flex.Bool
			to   *bool
		}{{s.Value.V.Terminate, &terminate}, {s.Value.V.Oldest, &oldest}, {s.Value.V.Ignore, &ignore}} {
			if x.from != nil {
				*x.to = bool(*x.from)
			}
		}
	}
	const where = " in Dispatcharr's settings, under User Limits."
	switch {
	case !terminate:
		return "Turn on Terminate on Limit Exceeded" + where, nil
	case !oldest:
		return "Turn on Terminate Oldest" + where, nil
	case !ignore:
		// Without it, joining the TV's channel would end the TV's stream, whose app would
		// come back and end ours, and so on.
		return "Turn on Ignore Same-Channel Connections" + where, nil
	}
	return "", nil
}

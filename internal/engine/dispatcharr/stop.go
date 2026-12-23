package dispatcharr

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// Stop implements model.Engine. id is the ID of an entry from InUse. A stream
// that is already gone is not an error.
func (e *Engine) Stop(ctx context.Context, id string) error {
	const op = "dispatcharr: stop"
	kind, rest, _ := strings.Cut(id, "|")
	channel, clientID, ok := strings.Cut(rest, "|")

	var path string
	var body any
	switch {
	case ok && kind == "live" && validUUID(channel) && clientID == "":
		path = "/proxy/ts/stop/" + channel // no reader listed: stop the channel
	case ok && kind == "live" && validUUID(channel) && validClientID(clientID):
		path, body = "/proxy/ts/stop_client/"+channel, map[string]string{"client_id": clientID}
	case ok && kind == "vod" && validClientID(clientID):
		path, body = "/proxy/vod/stop_client/", map[string]string{"client_id": clientID}
	case ok && kind == "catchup" && validClientID(clientID):
		path, body = "/proxy/catchup/stop_client/", map[string]string{"session_id": clientID}
	default:
		return &neterr.Error{Op: op, Why: "not a stream handle"}
	}
	err := e.call(ctx, op, http.MethodPost, path, body, nil)
	if errors.Is(err, model.ErrGone) {
		return nil
	}
	return err
}

var _ model.Noticer = (*Engine)(nil)

// Gone implements model.Noticer. A channel sends its next piece, of a megabyte, after a few
// seconds, and only then finds that nobody is there. A film writes all the time and finds out
// at once; its session is not to be stopped, because the next part of the film belongs to it.
func (e *Engine) Gone(ctx context.Context, id string) error {
	if _, client, _ := strings.Cut(strings.TrimPrefix(id, "live|"), "|"); !strings.HasPrefix(id, "live|") || client == "" {
		return nil
	}
	return e.Stop(ctx, id)
}

// validUUID guards what goes into a path.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func validClientID(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '_' && c != '-' && c != '.' && c != ':' {
			return false
		}
	}
	return true
}

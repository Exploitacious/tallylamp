package img

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Exploitacious/tallylamp/internal/netguard"
)

// A picture somebody gives a channel by its address. It is fetched once, made small and handed
// back to be kept, so that its server is never asked again and may go away.

// ownWidth is the widest a channel's own picture is kept: more than any plate shows.
const ownWidth = 500

// Why an address gave no picture.
var (
	ErrAddress = errors.New("img: not a web address")
	ErrPicture = errors.New("img: no picture there")
	ErrReach   = errors.New("img: nobody answers there")
)

// Take fetches the picture at an address a grown-up typed, which may be one inside the house, and
// returns it as it is to be kept and the id it is served under (Config.Own).
func (s *Service) Take(ctx context.Context, address string) (id string, body []byte, err error) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	// The parse error quotes its input, and nobody is to read an address in a log.
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(address) > 2000 {
		return "", nil, ErrAddress
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	client := netguard.New(netguard.Typed(u, nil))
	if t, ok := client.Transport.(*http.Transport); ok {
		t.DisableKeepAlives = true
	}
	data, err := s.fetch(ctx, client, u.String())
	var no *refusal
	switch {
	case errors.As(err, &no):
		return "", nil, ErrPicture
	case err != nil:
		return "", nil, ErrReach
	}
	if body, _, _, err = render(data, Logo, ownWidth); err != nil {
		return "", nil, ErrPicture
	}
	sum := sha256.Sum256(append([]byte("own\x00"), body...))
	return hex.EncodeToString(sum[:12]), body, nil
}

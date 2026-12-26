package img

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/Exploitacious/tallylamp/internal/neterr"
	"github.com/Exploitacious/tallylamp/internal/netguard"
)

const maxBytes = 10 << 20

// refusal is a failure that will not mend itself soon.
type refusal struct{ why string }

func (r *refusal) Error() string { return "img: " + r.why }

// download gets the bytes of a picture, within a size and a time.
func (s *Service) download(ref string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(s.ctx, s.cfg.Timeout)
	defer cancel()
	return s.fetch(ctx, s.client, ref)
}

func (s *Service) fetch(ctx context.Context, client *http.Client, ref string) ([]byte, error) {
	const op = "img: fetch"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref, nil)
	if err != nil {
		return nil, &refusal{"unusable address"}
	}
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	req.Header.Set("Accept", "image/webp,image/jpeg,image/png,image/gif")
	resp, err := client.Do(req)
	switch {
	case errors.Is(err, netguard.ErrPrivate):
		return nil, &refusal{"that address is not public"}
	case errors.Is(err, netguard.ErrRedirect):
		return nil, &refusal{"redirect refused"}
	case err != nil:
		return nil, neterr.New(op, nil, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout:
		return nil, &neterr.Error{Op: op, Status: resp.StatusCode}
	case resp.StatusCode != http.StatusOK:
		return nil, &refusal{"no picture there"}
	case resp.ContentLength > maxBytes:
		return nil, &refusal{"too large"}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	switch {
	case err != nil:
		return nil, neterr.New(op, nil, err)
	case len(data) > maxBytes:
		return nil, &refusal{"too large"}
	}
	return data, nil
}

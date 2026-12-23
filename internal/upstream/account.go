package upstream

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/internal/flex"
	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

// Account implements model.Lister. ServerZone is an IANA name, or "+02:00" when
// the server only shows its offset, and is what catch-up times are written in.
func (c *Client) Account(ctx context.Context) (model.Account, error) {
	const op = "upstream: account"
	body, err := c.call(ctx, op, "player_api.php", nil)
	if err != nil {
		return model.Account{}, err
	}
	defer body.Close()
	var in struct {
		User flex.Object[struct {
			Auth    *flex.Bool  `json:"auth"`
			Status  flex.String `json:"status"`
			Expires flex.Int    `json:"exp_date"`
			Max     flex.Int    `json:"max_connections"`
			Active  flex.Int    `json:"active_cons"`
		}] `json:"user_info"`
		Server flex.Object[struct {
			Zone  flex.String `json:"timezone"`
			Stamp flex.Int    `json:"timestamp_now"`
			Now   flex.String `json:"time_now"`
		}] `json:"server_info"`
	}
	if err := decodeObject(body, op, &in); err != nil {
		return model.Account{}, err
	}
	u := &in.User.V
	switch {
	case !in.User.OK:
		return model.Account{}, &neterr.Error{Op: op, Why: "not an account answer", Kind: model.ErrUnavailable}
	case u.Auth != nil && !bool(*u.Auth):
		return model.Account{}, &neterr.Error{Op: op, Why: "sign-in refused", Kind: model.ErrDenied}
	}
	name, zone := serverZone(clean(in.Server.V.Zone, 64), int64(in.Server.V.Stamp), clean(in.Server.V.Now, 32))
	c.mu.Lock()
	c.zone = zone
	c.mu.Unlock()
	return model.Account{
		Status:         clean(u.Status, 32),
		Expires:        unix(int64(u.Expires)),
		MaxConnections: bounded(int64(u.Max), 0, 100_000),
		Active:         bounded(int64(u.Active), 0, 100_000),
		ServerZone:     name,
	}, nil
}

// serverZone takes the named zone, else the offset between the server's clock
// and its timestamp, else UTC.
func serverZone(name string, stamp int64, now string) (string, *time.Location) {
	if name != "" && name != "Local" {
		if loc, err := time.LoadLocation(name); err == nil {
			return name, loc
		}
	}
	if wall, err := time.Parse(time.DateTime, now); err == nil && stamp > 0 {
		offset := wall.Sub(time.Unix(stamp, 0)).Round(15 * time.Minute)
		if offset != 0 && offset.Abs() <= 14*time.Hour {
			sign, a := "+", int(offset.Minutes())
			if a < 0 {
				sign, a = "-", -a
			}
			label := fmt.Sprintf("%s%02d:%02d", sign, a/60, a%60)
			return label, time.FixedZone(label, int(offset.Seconds()))
		}
	}
	return "UTC", time.UTC
}

func (c *Client) serverZone(ctx context.Context) (*time.Location, error) {
	c.mu.Lock()
	zone := c.zone
	c.mu.Unlock()
	if zone != nil {
		return zone, nil
	}
	// Someone is waiting for a picture: no list-sized patience here.
	quick, cancel := context.WithTimeout(ctx, c.cfg.FirstByte)
	defer cancel()
	if _, err := c.Account(quick); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.zone, nil
}

// Guide implements model.Lister: the XMLTV document, which the caller closes.
// A gzipped file is unpacked.
func (c *Client) Guide(ctx context.Context) (io.ReadCloser, error) {
	const op = "upstream: guide"
	resp, s, err := c.get(ctx, c.api, op, c.apiURL("xmltv.php", url.Values{}), nil,
		deadlines{first: c.cfg.ListFirstByte, idle: c.cfg.ListIdle, total: c.cfg.ListTotal})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		s.Close()
		return nil, statusError(op, resp.StatusCode, false)
	}
	if strings.HasSuffix(mediaType(resp), "json") {
		s.Close()
		return nil, &neterr.Error{Op: op, Why: "the answer is not a guide", Kind: model.ErrUnavailable}
	}
	body, err := unpack(op, s)
	if err != nil {
		return nil, err
	}
	return unpacked{&capped{r: body, op: op, all: maxBody, row: maxBody}, s}, nil
}

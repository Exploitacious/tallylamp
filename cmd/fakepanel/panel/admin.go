package panel

import (
	"crypto/sha1"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Exploitacious/tallylamp/cmd/fakepanel/catalog"
)

// The Dispatcharr-shaped admin endpoints let the engine extras be tested
// without Dispatcharr. Stream URLs in stats carry credential-shaped text on
// purpose: it must never reach a browser or a log.
const canaryURL = "http://provider.invalid/live/CANARY-PROVIDER-USER/CANARY-PROVIDER-PASS/%d.ts"

// channelUUID is the stable uuid Dispatcharr gives a channel.
func channelUUID(id int) string {
	s := sha1.Sum(fmt.Appendf(nil, "channel/%d", id))
	s[6], s[8] = s[6]&0x0f|0x50, s[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}

func contentUUID(source string) string {
	s := sha1.Sum([]byte(source))
	return fmt.Sprintf("%x-%x-%x-%x-%x", s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}

func (p *Panel) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p.cfg.AdminKey == "" {
			http.NotFound(w, r)
			return
		}
		key := r.Header.Get("X-API-Key")
		if key == "" {
			key, _ = strings.CutPrefix(r.Header.Get("Authorization"), "ApiKey ")
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(p.cfg.AdminKey)) != 1 {
			writeJSON(w, http.StatusUnauthorized, obj{"detail": "Authentication credentials were not provided."})
			return
		}
		next(w, r)
	}
}

func channelOfSource(cat *catalog.Catalog, source string) *catalog.Channel {
	raw, ok := strings.CutPrefix(source, "live:")
	if !ok {
		return nil
	}
	id, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	return cat.Channel(id)
}

func unix(t time.Time) float64 { return float64(t.UnixMilli()) / 1000 }

func userID(account, main string) string {
	if account == main {
		return "1"
	}
	return "2"
}

func (p *Panel) client(c Conn) obj {
	agent := c.Client
	return obj{
		"client_id": c.ID, "user_id": userID(c.Account, p.cfg.User), "ip_address": c.Addr, "user_agent": agent,
		"connected_at": unix(c.Since), "output_format": "mpegts", "output_profile_id": nil,
	}
}

func (p *Panel) stats(w http.ResponseWriter, _ *http.Request) {
	active, _, _ := p.line.snapshot()
	now := unix(time.Now())
	live := []obj{}
	byChannel := map[int]obj{}
	vod := []obj{}
	catchup := []obj{}
	for _, c := range append(active, p.line.ended()...) {
		switch c.Kind {
		case KindLive:
			ch := channelOfSource(p.cat, c.Source)
			if ch == nil {
				continue
			}
			e := byChannel[ch.ID]
			if e == nil {
				e = obj{
					"channel_id": channelUUID(ch.ID), "channel_name": p.name(ch), "stream_id": ch.ID, "state": "active",
					"url": fmt.Sprintf(canaryURL, ch.ID), "uptime": now - unix(c.Since), "started_at": unix(c.Since),
					"logo_id": ch.Brand.LogoID, "clients": []obj{}, "client_count": 0,
				}
				byChannel[ch.ID] = e
				live = append(live, e)
			}
			if c.Empty {
				continue
			}
			e["clients"] = append(e["clients"].([]obj), p.client(c))
			e["client_count"] = e["client_count"].(int) + 1
		case KindMovie, KindSeries:
			name, kind := c.Source, "movie"
			meta := obj{"url": fmt.Sprintf(canaryURL, 0), "duration_secs": 6000}
			if c.Kind == KindSeries {
				kind = "episode"
			}
			if raw, ok := strings.CutPrefix(c.Source, "movie:"); ok {
				id, _ := strconv.Atoi(raw)
				if m := p.film(id); m != nil {
					name = m.Name
				}
			} else if raw, ok := strings.CutPrefix(c.Source, "episode:"); ok {
				id, _ := strconv.Atoi(raw)
				id, _ = p.real("episode", id)
				if s, e := p.cat.SeriesOfEpisode(id); e != nil {
					name = s.Name + " - " + e.Title
					meta = obj{"series_name": s.Name, "episode_name": e.Title, "season_number": e.Season, "episode_number": e.Number, "duration_secs": 2400}
				}
			}
			vod = append(vod, obj{
				"content_type": kind, "content_uuid": contentUUID(c.Source), "content_name": name,
				"content_metadata": meta, "connection_count": 1,
				"connections": []obj{{
					"client_id": c.ID, "client_ip": c.Addr, "user_id": userID(c.Account, p.cfg.User),
					// Dispatcharr sends some of these numbers as text.
					"user_agent": c.Client, "connected_at": fmt.Sprint(unix(c.Since)), "last_activity": fmt.Sprint(unix(c.Moved)), "bytes_sent": c.Bytes,
					"last_seek_timestamp": 0.0, "total_content_size": 0,
				}},
			})
		case KindTimeshift:
			ch := channelOfSource(p.cat, c.Source)
			if ch == nil {
				continue
			}
			catchup = append(catchup, obj{
				"session_id": c.ID, "channel_id": ch.ID, "channel_uuid": channelUUID(ch.ID), "channel_name": p.name(ch),
				"connection_count": 1, "connections": []obj{p.client(c)},
			})
		}
	}
	writeJSON(w, http.StatusOK, obj{
		"live":      obj{"channels": live, "count": len(live)},
		"vod":       obj{"vod_connections": vod, "total_connections": len(vod), "timestamp": now},
		"catchup":   obj{"timeshift_sessions": catchup, "total_connections": len(catchup), "timestamp": now},
		"timestamp": now,
	})
}

func (p *Panel) stopClient(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, obj{"error": "Invalid JSON"})
		return
	}
	if body.ClientID == "" {
		writeJSON(w, http.StatusBadRequest, obj{"error": "No client_id provided"})
		return
	}
	uuid := r.PathValue("uuid")
	n := p.line.cut(func(c *Conn) bool {
		if c.ID != body.ClientID {
			return false
		}
		ch := channelOfSource(p.cat, c.Source)
		return uuid == "" || (ch != nil && channelUUID(ch.ID) == uuid)
	}, errCut)
	if n == 0 {
		writeJSON(w, http.StatusNotFound, obj{"error": "Client not found"})
		return
	}
	writeJSON(w, http.StatusOK, obj{"message": "Client stop request processed", "channel_id": uuid, "client_id": body.ClientID, "locally_processed": true})
}

func (p *Panel) stopChannel(w http.ResponseWriter, r *http.Request) {
	uuid := r.PathValue("uuid")
	n := p.line.cut(func(c *Conn) bool {
		ch := channelOfSource(p.cat, c.Source)
		return ch != nil && channelUUID(ch.ID) == uuid
	}, errCut)
	if n == 0 {
		writeJSON(w, http.StatusNotFound, obj{"error": "Channel not found"})
		return
	}
	writeJSON(w, http.StatusOK, obj{"message": "Channel stop request processed", "channel_id": uuid})
}

func (p *Panel) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/core/version/", func(w http.ResponseWriter, r *http.Request) {
		if p.cfg.AdminKey == "" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, obj{"version": "0.35.0", "timestamp": nil})
	})
	mux.HandleFunc("GET /api/accounts/users/me/", p.admin(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, obj{"id": 1, "username": "admin", "user_level": 10, "custom_properties": obj{}})
	}))
	mux.HandleFunc("POST /api/channels/channels/by-uuids/", p.admin(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			UUIDs []string `json:"uuids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			http.Error(w, "unreadable", http.StatusBadRequest)
			return
		}
		out := []obj{}
		for _, ch := range p.cat.Channels {
			if id := channelUUID(ch.ID); slices.Contains(in.UUIDs, id) {
				out = append(out, obj{"id": ch.ID, "uuid": id, "name": p.name(ch)})
			}
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /api/accounts/users/", p.admin(func(w http.ResponseWriter, _ *http.Request) {
		limit := 0
		if p.cfg.LimitOutside {
			limit = 1
		}
		writeJSON(w, http.StatusOK, []obj{
			{"id": userID(p.cfg.User, p.cfg.User), "username": p.cfg.User, "stream_limit": 0},
			{"id": userID(p.cfg.OutsideUser, p.cfg.User), "username": p.cfg.OutsideUser, "stream_limit": limit},
		})
	}))
	mux.HandleFunc("GET /api/core/settings/", p.admin(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []obj{{"id": 1, "key": "user_limit_settings", "value": obj{
			"terminate_on_limit_exceeded": true, "terminate_oldest": true, "ignore_same_channel_connections": true,
		}}})
	}))
	mux.HandleFunc("GET /api/channels/channels/summary/", p.admin(func(w http.ResponseWriter, _ *http.Request) {
		writeList(w, func(yield func(any) bool) {
			for _, ch := range p.cat.Channels {
				if !yield(obj{
					"id": ch.ID, "uuid": channelUUID(ch.ID), "name": p.name(ch), "channel_number": ch.Num,
					"logo_id": ch.Brand.LogoID, "channel_group_id": ch.Cat.ID, "epg_data_id": ch.Num,
				}) {
					return
				}
			}
		})
	}))
	mux.HandleFunc("GET /api/core/logs/dispatcharr.log/", p.admin(p.serveLog))
	mux.HandleFunc("GET /proxy/stats/", p.admin(p.stats))
	mux.HandleFunc("GET /api/vod/movies/{id}/providers/", p.admin(p.copiesOf))
	mux.HandleFunc("GET /api/vod/series/{id}/episodes/", p.admin(p.episodesOf))
	mux.HandleFunc("GET /api/vod/movies/{$}", p.admin(p.search("movie")))
	mux.HandleFunc("GET /api/vod/series/{$}", p.admin(p.search("series")))
	mux.HandleFunc("POST /proxy/ts/stop_client/{uuid}", p.admin(p.stopClient))
	mux.HandleFunc("POST /proxy/vod/stop_client/", p.admin(p.stopClient))
	mux.HandleFunc("POST /proxy/ts/stop/{uuid}", p.admin(p.stopChannel))
	mux.HandleFunc("DELETE /proxy/ts/stop/{uuid}", p.admin(p.stopChannel))
}

// Package push tells a screen something while Tallylamp is closed on it, through the push
// service of the browser's maker. Nothing is sent before somebody asked for it on that very
// screen, and never to a kid's.
//
// What leaves the house: an encrypted message of always the same length to an address the
// browser gave us. The push service sees that this house told this browser something, and
// when; what it says can be read by the browser alone. docs/NOTIFICATIONS.md.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Exploitacious/tallylamp/internal/neterr"
	"github.com/Exploitacious/tallylamp/internal/store"
)

const (
	keyName   = store.PushKeySetting
	sendLimit = 20 * time.Second
	atOnce    = 4
	mostHour  = 12 // to one screen
	mostDay   = 40
	againIn   = 30 * time.Second // after a push service that was busy
)

// ErrAddress is an address no browser gives out.
var ErrAddress = errors.New("push: not a push service we know")

// ErrKid is a screen that gets none.
var ErrKid = errors.New("push: not for a kid's screen")

// services are the push services browsers use. The address comes from a client, and
// whatever it names is asked by this server, so nothing else is let through.
var services = []string{
	"fcm.googleapis.com", "jmt17.google.com", // Chrome, Edge on Android, Brave, Samsung Internet
	".push.services.mozilla.com", // Firefox
	".push.apple.com",            // Safari and apps on the Home Screen
	".notify.windows.com",        // Edge on Windows
}

func known(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") && slices.ContainsFunc(services, func(s string) bool {
		return host == s || strings.HasPrefix(s, ".") && strings.HasSuffix(host, s)
	})
}

// Note is one message.
type Note struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Path  string `json:"path"` // inside the app, "watch/c:us:cnn"
	// Tag names what it is about: a second one about the same thing takes its place.
	Tag string `json:"tag"`
	// Until is when it is of no use any more; the push service drops it then.
	Until time.Time `json:"-"`
}

// Options are for tests, and for who is on.
type Options struct {
	Online func(screen string) bool // Tallylamp is open there, so it is told there
	Log    *slog.Logger
	HTTP   *http.Client
	Allow  func(*url.URL) bool
	Now    func() time.Time
}

// Service is safe for concurrent use.
type Service struct {
	st   *store.Store
	o    Options
	sign *signer
	jobs chan struct{}
	wg   sync.WaitGroup
	ctx  context.Context
	stop context.CancelFunc

	mu   sync.Mutex
	sent map[string][]time.Time // by screen, within a day
}

// New reads the house's key, or makes one the first time.
func New(ctx context.Context, st *store.Store, o Options) (*Service, error) {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Allow == nil {
		o.Allow = known
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	var secret string
	ok, err := st.Setting(ctx, keyName, &secret)
	if err != nil {
		return nil, fmt.Errorf("push: reading the house's key: %w", err)
	}
	if !ok {
		if secret, err = newSigner(); err != nil {
			return nil, err
		}
		if err := st.SetSetting(ctx, keyName, secret); err != nil {
			return nil, fmt.Errorf("push: keeping the house's key: %w", err)
		}
	}
	s := &Service{st: st, o: o, jobs: make(chan struct{}, atOnce), sent: map[string][]time.Time{}}
	s.ctx, s.stop = context.WithCancel(context.Background())
	if s.sign, err = openSigner(secret); err != nil {
		return nil, err
	}
	return s, nil
}

// Close waits for what is being sent, for a moment.
func (s *Service) Close() {
	t := time.AfterFunc(2*time.Second, s.stop)
	s.wg.Wait()
	t.Stop()
	s.stop()
}

// Key is what a browser needs to subscribe.
func (s *Service) Key() string { return s.sign.public }

// On says whether a screen is told things while it is closed.
func (s *Service) On(ctx context.Context, screen string) (bool, error) {
	_, err := s.st.Push(ctx, screen)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// Keep saves the address a browser gave for one screen and one person.
func (s *Service) Keep(ctx context.Context, p store.Push) error {
	u, err := url.Parse(p.Endpoint)
	if err != nil || len(p.Endpoint) > 1000 || !s.o.Allow(u) {
		return ErrAddress
	}
	key, err1 := b64.DecodeString(strings.TrimRight(p.Key, "="))
	auth, err2 := b64.DecodeString(strings.TrimRight(p.Auth, "="))
	if err1 != nil || err2 != nil {
		return ErrAddress
	}
	if _, err := encrypt(nil, key, auth); err != nil {
		return ErrAddress
	}
	if ok, err := s.may(ctx, p); err != nil {
		return err
	} else if !ok {
		return ErrKid
	}
	return s.st.SavePush(ctx, p)
}

// Forget ends it.
func (s *Service) Forget(ctx context.Context, screen string) error {
	return s.st.DeletePush(ctx, screen)
}

// may says whether a screen and its person get any at all: it is not a kid's, and no kid
// sits in front of it now.
func (s *Service) may(ctx context.Context, p store.Push) (bool, error) {
	d, err := s.st.Device(ctx, p.Screen)
	if err != nil {
		return false, err
	}
	for _, id := range []string{p.Profile, d.Profile} {
		if id == "" {
			continue
		}
		who, err := s.st.Profile(ctx, id)
		if err != nil {
			return false, err
		}
		if who.Kind == store.Kid {
			return false, nil
		}
	}
	return d.Trust != store.TrustKid, nil
}

// ToProfile tells a person's screens where Tallylamp is closed, and says how many.
func (s *Service) ToProfile(ctx context.Context, profile string, n Note) int {
	all, err := s.st.Pushes(ctx, profile)
	if err != nil {
		s.o.Log.Error("push: reading who wants to be told", "err", err)
		return 0
	}
	told := 0
	for _, p := range all {
		if s.tell(ctx, p, n) {
			told++
		}
	}
	return told
}

// ToScreen tells one screen, if Tallylamp is closed there and somebody asked for it.
func (s *Service) ToScreen(ctx context.Context, screen string, n Note) bool {
	p, err := s.st.Push(ctx, screen)
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		s.o.Log.Error("push: reading who wants to be told", "err", err)
		return false
	}
	return s.tell(ctx, p, n)
}

func (s *Service) tell(ctx context.Context, p store.Push, n Note) bool {
	if s.o.Online != nil && s.o.Online(p.Screen) {
		return false
	}
	ok, err := s.may(ctx, p)
	if err != nil {
		s.o.Log.Warn("push: whose screen it is could not be told", "err", err)
		return false
	}
	if !ok || !s.room(p.Screen) {
		return false
	}
	s.wg.Go(func() {
		select {
		case s.jobs <- struct{}{}:
		case <-s.ctx.Done():
			return
		}
		defer func() { <-s.jobs }()
		s.deliver(p, n)
	})
	return true
}

// room keeps one screen from being told too much, whatever the reason.
func (s *Service) room(screen string) bool {
	now := s.o.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	day := slices.DeleteFunc(s.sent[screen], func(t time.Time) bool { return now.Sub(t) > 24*time.Hour })
	hour := 0
	for _, t := range day {
		if now.Sub(t) <= time.Hour {
			hour++
		}
	}
	if hour >= mostHour || len(day) >= mostDay {
		s.sent[screen] = day
		s.o.Log.Warn("push: a screen was told enough for now")
		return false
	}
	s.sent[screen] = append(day, now)
	return true
}

func (s *Service) deliver(p store.Push, n Note) {
	for try := 1; ; try++ {
		wait, err := s.send(p, n)
		if err == nil {
			return
		}
		s.o.Log.Warn("push: a message was not taken", "err", err)
		if wait <= 0 || try > 1 {
			return
		}
		select {
		case <-time.After(wait):
		case <-s.ctx.Done():
			return
		}
	}
}

// send posts one message. wait is set when it may be tried again. The error names no
// address: the one a browser gave is the permission to write to it.
func (s *Service) send(p store.Push, n Note) (wait time.Duration, err error) {
	ctx, cancel := context.WithTimeout(s.ctx, sendLimit)
	defer cancel()
	to, err := url.Parse(p.Endpoint)
	if err != nil {
		return 0, ErrAddress
	}
	key, err1 := b64.DecodeString(strings.TrimRight(p.Key, "="))
	auth, err2 := b64.DecodeString(strings.TrimRight(p.Auth, "="))
	message, err3 := json.Marshal(n)
	if err := errors.Join(err1, err2, err3); err != nil {
		return 0, err
	}
	body, err := encrypt(message, key, auth)
	if err != nil {
		return 0, err
	}
	now := s.o.Now()
	pass, err := s.sign.authorize(to.Scheme+"://"+to.Host, now)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, ErrAddress
	}
	life := 15 * time.Minute
	if !n.Until.IsZero() {
		life = max(0, n.Until.Sub(now))
	}
	req.Header.Set("Authorization", pass)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(life.Seconds())))
	req.Header.Set("Urgency", "high") // it is about something that begins now
	res, err := s.o.HTTP.Do(req)
	if err != nil {
		return againIn, neterr.New("push: sending", nil, err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096)) // nothing in it matters
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		return 0, nil
	case code == http.StatusNotFound || code == http.StatusGone:
		// Taken back in the browser, or the browser is gone.
		if err := s.st.DeletePush(ctx, p.Screen); err != nil {
			return 0, err
		}
		return 0, errors.New("push: the browser does not want any more; forgotten")
	case code == http.StatusTooManyRequests || code >= 500:
		wait = againIn
		if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
			wait = min(time.Duration(n)*time.Second, 5*time.Minute)
		}
		return wait, &neterr.Error{Op: "push: sending", Status: code}
	default:
		return 0, &neterr.Error{Op: "push: sending", Status: code}
	}
}

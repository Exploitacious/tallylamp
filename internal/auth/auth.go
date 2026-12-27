// Package auth is who may do what: the household password, the sessions of
// signed-in screens, profiles and their PINs, pairing a TV by code, and where
// a request comes from.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/argon2"

	"github.com/Exploitacious/tallylamp/internal/config"
	"github.com/Exploitacious/tallylamp/internal/store"
)

// Error is a refusal with a sentence for the person who asked.
type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return "auth: " + e.Code }

func refuse(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

const (
	// SessionLife is how long a screen stays signed in without being used.
	SessionLife = 365 * 24 * time.Hour
	renewEvery  = 24 * time.Hour
	touchEvery  = 5 * time.Minute

	// CookieName holds the session token.
	CookieName = "tallylamp"
)

// Params are the argon2id costs.
type Params struct {
	Time, Memory uint32 // memory in KiB
	Threads      uint8
}

var defaultParams = Params{Time: 2, Memory: 46 * 1024, Threads: 1}

// Options configure a Service.
type Options struct {
	HouseNets      []netip.Prefix // empty: private ranges
	TrustedProxies []netip.Prefix
	Now            func() time.Time
	Params         *Params // nil: production costs
}

// Service answers who is asking.
type Service struct {
	st      *store.Store
	now     func() time.Time
	params  Params
	house   []netip.Prefix
	proxies []netip.Prefix
	hashing chan struct{} // bounds argon2's memory

	throttle throttle
	proxy    watchProxy
	keys     throttle // of other programs: their mistakes do not keep people out

	// people serialises profile and screen changes and PIN tries, so the rules
	// about adults and PINs hold however requests interleave.
	people sync.Mutex

	mu         sync.Mutex
	setupToken string
	pairs      map[string]*pair // by secret
}

// New returns a Service over the store.
func New(st *store.Store, o Options) *Service {
	s := &Service{
		st: st, now: o.Now, params: defaultParams, house: o.HouseNets, proxies: o.TrustedProxies,
		hashing: make(chan struct{}, 2), pairs: map[string]*pair{},
	}
	if s.now == nil {
		s.now = time.Now
	}
	if o.Params != nil {
		s.params = *o.Params
	}
	s.throttle.now, s.keys.now = s.now, s.now
	return s
}

// ---- secrets ----

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails (crypto/rand since Go 1.24)
	return b
}

// letters are the ones a person can't mistake for another.
const letters = "ABCDEFGHJKMNPQRSTUVWXYZ"

func code(alphabet string, n int) string {
	out := make([]byte, 0, n)
	// Bytes at or above limit would favor the first letters. limit is 256 for an
	// alphabet that divides it, so it must not be a byte.
	limit := 256 - 256%len(alphabet)
	for len(out) < n {
		for _, b := range random(n) {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out)
}

var b64 = base64.RawStdEncoding

func (s *Service) work(ctx context.Context) (func(), error) {
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Hash makes an argon2id string for a password or PIN.
func (s *Service) Hash(ctx context.Context, secret string) (string, error) {
	done, err := s.work(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	salt := random(16)
	p := s.params
	key := argon2.IDKey([]byte(secret), salt, p.Time, p.Memory, p.Threads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

var errBadHash = errors.New("auth: stored hash is unreadable")

func (s *Service) verify(ctx context.Context, encoded, secret string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return false, errBadHash
	}
	// Bounded: an imported hash must not be able to exhaust the machine.
	if p.Memory > 256*1024 || p.Time < 1 || p.Time > 10 || p.Threads < 1 {
		return false, errBadHash
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) < 16 {
		return false, errBadHash
	}
	done, err := s.work(ctx)
	if err != nil {
		return false, err
	}
	defer done()
	got := argon2.IDKey([]byte(secret), salt, p.Time, p.Memory, p.Threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// ---- first run ----

// SetUp reports whether the household exists.
func (s *Service) SetUp(ctx context.Context) (bool, error) {
	_, ok, err := s.st.PasswordHash(ctx)
	return ok, err
}

// NewSetupToken makes the token first run asks for. The caller prints it once.
func (s *Service) NewSetupToken() string {
	raw := code(letters+"23456789", 12)
	s.mu.Lock()
	s.setupToken = raw
	s.mu.Unlock()
	return raw[:4] + "-" + raw[4:8] + "-" + raw[8:]
}

func normalizeCode(c string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(c))
}

// CheckSetupToken accepts the printed token, slowing down guesses by address.
func (s *Service) CheckSetupToken(addr netip.Addr, token string) error {
	release, err := s.throttle.begin(addr)
	if err != nil {
		return err
	}
	s.mu.Lock()
	want := s.setupToken
	s.mu.Unlock()
	if want == "" || subtle.ConstantTimeCompare([]byte(normalizeCode(token)), []byte(want)) != 1 {
		release(wrong)
		return refuse(http.StatusUnauthorized, "bad_token", "That setup token isn't right. Check it in the server's startup log.")
	}
	release(right)
	return nil
}

func checkPassword(p string) error {
	if len(p) < config.MinPassword || len(p) > 200 {
		return refuse(http.StatusBadRequest, "weak_password", fmt.Sprintf("Choose a password with at least %d characters.", config.MinPassword))
	}
	return nil
}

// Setup creates the household with its first adult. The caller has already
// checked the setup token (or runs unattended from its own configuration).
func (s *Service) Setup(ctx context.Context, password, profile string, src store.Source) (store.Profile, error) {
	var first store.Profile
	if err := checkPassword(password); err != nil {
		return first, err
	}
	name, err := profileName(profile)
	if err != nil {
		return first, err
	}
	hash, err := s.Hash(ctx, password)
	if err != nil {
		return first, err
	}
	first = store.Profile{ID: newID(), Name: name, Kind: store.Adult, Color: "news"}
	if err := s.st.Setup(ctx, hash, first, src); err != nil {
		if errors.Is(err, store.ErrAlreadySetUp) {
			return first, ErrAlreadySetUp
		}
		return first, err
	}
	s.mu.Lock()
	s.setupToken = ""
	s.mu.Unlock()
	return first, nil
}

// ChangePassword gives the house another password for somebody who knows the present one.
// Guesses at it are slowed down by address like those of the sign-in.
func (s *Service) ChangePassword(ctx context.Context, addr netip.Addr, old, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	if err := s.knows(ctx, addr, old); err != nil {
		return err
	}
	hash, err := s.Hash(ctx, password)
	if err != nil {
		return err
	}
	return s.st.SetPasswordHash(ctx, hash)
}

// SetPassword is UsePassword for somebody who has forgotten the present one and says so on
// the server: a house that is not set up yet is worth a word there.
func (s *Service) SetPassword(ctx context.Context, password string) error {
	if done, err := s.SetUp(ctx); err != nil {
		return err
	} else if !done {
		return refuse(http.StatusConflict, "not_set_up", "Finish setting up Tallylamp first.")
	}
	_, err := s.UsePassword(ctx, password)
	return err
}

// UsePassword makes this the household password, and says whether it was another one
// before. It is for whoever runs the server; nobody is asked for the old one.
func (s *Service) UsePassword(ctx context.Context, password string) (changed bool, err error) {
	if err := checkPassword(password); err != nil {
		return false, err
	}
	now, ok, err := s.st.PasswordHash(ctx)
	if err != nil || !ok {
		return false, err
	}
	if same, err := s.verify(ctx, now, password); err != nil && !errors.Is(err, errBadHash) || same {
		return false, err
	}
	hash, err := s.Hash(ctx, password)
	if err != nil {
		return false, err
	}
	return true, s.st.SetPasswordHash(ctx, hash)
}

// ErrAlreadySetUp refuses a second first run.
var ErrAlreadySetUp = refuse(http.StatusConflict, "already_set_up", "This Tallylamp is already set up. Sign in instead.")

// ---- sessions ----

func newID() string { return hex.EncodeToString(random(8)) }

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

var screenKinds = map[string]string{"desktop": "Computer", "phone": "Phone", "tablet": "Tablet", "tv": "TV"}

// cleanName trims a name a person typed and drops control characters.
func cleanName(n string, max int) string {
	n = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, n))
	if r := []rune(n); len(r) > max {
		n = strings.TrimSpace(string(r[:max]))
	}
	return n
}

// NewSession signs a screen in and returns the token for its cookie.
func (s *Service) NewSession(ctx context.Context, name, kind, trust, profile string) (string, store.Device, error) {
	return s.newSession(ctx, store.Device{Name: name, Kind: kind, Trust: trust, Profile: profile})
}

func (s *Service) newSession(ctx context.Context, d store.Device) (string, store.Device, error) {
	if screenKinds[d.Kind] == "" {
		d.Kind = "desktop"
	}
	if d.Name = cleanName(d.Name, 40); d.Name == "" {
		d.Name = screenKinds[d.Kind]
	}
	token := base64.RawURLEncoding.EncodeToString(random(32))
	now := s.now().Unix()
	d.ID, d.Created, d.LastSeen, d.Renewed = newID(), now, now, now
	if err := s.st.CreateDevice(ctx, d, tokenHash(token)); err != nil {
		return "", store.Device{}, err
	}
	return token, d, nil
}

// SignIn checks the household password and signs the screen in. A new screen is
// "shared" until an adult says whose it is.
func (s *Service) SignIn(ctx context.Context, addr netip.Addr, password, name, kind string) (string, store.Device, error) {
	if err := s.knows(ctx, addr, password); err != nil {
		return "", store.Device{}, err
	}
	return s.newScreen(ctx, name, kind, false)
}

// newScreen signs in a screen nobody has said anything about. When one person lives here
// and has no PIN, it is theirs to begin with: there is nothing to choose. Otherwise nothing
// can be read or played on it before somebody was picked.
func (s *Service) newScreen(ctx context.Context, name, kind string, first bool) (string, store.Device, error) {
	people, err := s.st.Profiles(ctx)
	if err != nil {
		return "", store.Device{}, err
	}
	who := ""
	if len(people) == 1 && people[0].PINHash == "" {
		who = people[0].ID
	}
	return s.newSession(ctx, store.Device{Name: name, Kind: kind, Trust: store.TrustShared, First: first, Profile: who})
}

// knows checks the household password, one try at a time per address.
func (s *Service) knows(ctx context.Context, addr netip.Addr, password string) error {
	hash, ok, err := s.st.PasswordHash(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return refuse(http.StatusConflict, "not_set_up", "Finish setting up Tallylamp before signing in.")
	}
	release, err := s.throttle.begin(addr)
	if err != nil {
		return err
	}
	good := false
	if len(password) <= 200 {
		good, err = s.verify(ctx, hash, password)
	}
	switch {
	case err != nil:
		release(unjudged)
		return err
	case !good:
		release(wrong)
		return refuse(http.StatusUnauthorized, "bad_password", "That household password isn't right. Try again.")
	}
	release(right)
	return nil
}

// ErrSignedOut means the token names no live session.
var ErrSignedOut = refuse(http.StatusUnauthorized, "signin_needed", "Sign in to continue.")

// Session resolves a cookie token. renew is true when the cookie should be sent
// again so the year slides forward.
func (s *Service) Session(ctx context.Context, token string) (d store.Device, renew bool, err error) {
	if token == "" || len(token) > 100 {
		return d, false, ErrSignedOut
	}
	d, err = s.st.DeviceByToken(ctx, tokenHash(token))
	if errors.Is(err, store.ErrNotFound) {
		return d, false, ErrSignedOut
	}
	if err != nil {
		return d, false, err
	}
	now := s.now()
	if now.Sub(time.Unix(d.LastSeen, 0)) > SessionLife {
		if err := s.st.DeleteDevice(ctx, d.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return d, false, err
		}
		return store.Device{}, false, ErrSignedOut
	}
	renew = now.Sub(time.Unix(d.Renewed, 0)) >= renewEvery
	if renew || now.Sub(time.Unix(d.LastSeen, 0)) >= touchEvery {
		d.LastSeen = now.Unix()
		if renew {
			d.Renewed = now.Unix()
		}
		if err := s.st.TouchDevice(ctx, d.ID, d.LastSeen, d.Renewed); err != nil {
			return d, false, err
		}
	}
	return d, renew, nil
}

// SignOut ends a screen's session.
func (s *Service) SignOut(ctx context.Context, device string) error {
	err := s.st.DeleteDevice(ctx, device)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// Cookie carries a session token; an empty token clears it.
func Cookie(token, path string, secure bool) *http.Cookie {
	c := &http.Cookie{
		Name: CookieName, Value: token, Path: path, HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(SessionLife / time.Second),
	}
	if token == "" {
		c.MaxAge = -1
	}
	return c
}

package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Exploitacious/tallylamp/internal/store"
)

func raw(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The example of RFC 8291, section 5 and appendix A.
func TestTheExampleOfTheStandard(t *testing.T) {
	ours, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := seal([]byte("When I grow up, I want to be a watermelon"),
		raw(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		raw(t, "BTBZMqHH6r4Tts7J_aSIgg"), ours, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Errorf("got  %s\nwant %s", b64.EncodeToString(got), want)
	}
}

// browser is the other end: it has the keys, and reads what a push service hands it.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{key: k, auth: make([]byte, 16)}
	rand.Read(b.auth)
	return b
}

func (b *browser) read(t *testing.T, body []byte) (n Note) {
	t.Helper()
	salt, theirs, sealed := body[:16], body[21:86], body[86:]
	pub, err := ecdh.P256().NewPublicKey(theirs)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := b.key.ECDH(pub)
	secret, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(theirs), 32)
	cek, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatal(err)
	}
	plain = bytes.TrimRight(plain, "\x00")
	if err := json.Unmarshal(plain[:len(plain)-1], &n); err != nil {
		t.Fatal(err)
	}
	return n
}

type world struct {
	t      *testing.T
	st     *store.Store
	s      *Service
	maker  *httptest.Server
	online map[string]bool
	now    time.Time

	mu     sync.Mutex
	got    []*http.Request
	bodies [][]byte
	answer int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := t.Context()
	w := &world{t: t, online: map[string]bool{}, now: time.Now(), answer: 201}
	var err error
	if w.st, err = store.Open(ctx, filepath.Join(t.TempDir(), "lamp.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.st.Close() })
	if err := w.st.Setup(ctx, "hash", store.Profile{ID: "sam", Name: "Sam", Kind: store.Adult, Color: "news"}, store.Source{}); err != nil {
		t.Fatal(err)
	}
	if err := w.st.CreateProfile(ctx, store.Profile{ID: "mila", Name: "Mila", Kind: store.Kid, Color: "kids"}); err != nil {
		t.Fatal(err)
	}
	for id, d := range map[string]store.Device{"phone": {Trust: store.TrustPersonal, Profile: "sam"}, "ipad": {Trust: store.TrustShared, Profile: "sam"}, "tablet": {Trust: store.TrustKid, Profile: "mila"}} {
		d.ID, d.Name, d.Kind = id, id, "phone"
		if err := w.st.CreateDevice(ctx, d, []byte(id)); err != nil {
			t.Fatal(err)
		}
	}
	w.maker = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.mu.Lock()
		defer w.mu.Unlock()
		w.got, w.bodies = append(w.got, r), append(w.bodies, b)
		rw.WriteHeader(w.answer)
	}))
	t.Cleanup(w.maker.Close)
	w.open()
	return w
}

func (w *world) open() {
	w.t.Helper()
	var err error
	if w.s, err = New(w.t.Context(), w.st, Options{Online: func(s string) bool { return w.online[s] }, Now: func() time.Time { return w.now },
		Allow: func(u *url.URL) bool { return "http://"+u.Host == w.maker.URL }}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) keep(screen, profile string, b *browser) error {
	return w.s.Keep(w.t.Context(), store.Push{Screen: screen, Profile: profile, Endpoint: w.maker.URL + "/to/" + screen,
		Key: b64.EncodeToString(b.key.PublicKey().Bytes()), Auth: b64.EncodeToString(b.auth)})
}

func TestTellingAClosedScreen(t *testing.T) {
	w, b := newWorld(t), newBrowser(t)
	ctx := t.Context()
	note := Note{Title: "Devils at Rangers", Body: "Starts in 5 min", Path: "watch/e:1:devils-rangers", Tag: "r:1", Until: w.now.Add(10 * time.Minute)}
	if n := w.s.ToProfile(ctx, "sam", note); n != 0 {
		t.Error("nobody asked for it")
	}
	if err := w.keep("phone", "sam", b); err != nil {
		t.Fatal(err)
	}
	w.online["phone"] = true
	if w.s.ToScreen(ctx, "phone", note) {
		t.Error("told outside although the app is open there")
	}
	w.online["phone"] = false
	if n := w.s.ToProfile(ctx, "sam", note); n != 1 {
		t.Fatalf("told %d screens", n)
	}
	w.s.wg.Wait()
	r := w.got[0]
	if got := b.read(t, w.bodies[0]); got.Title != note.Title || got.Path != note.Path || got.Body != note.Body {
		t.Errorf("the browser reads %+v", got)
	}
	if r.Header.Get("TTL") != "600" || r.Header.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("headers %v", r.Header)
	}
	// The push service checks the signature with the key the browser was given.
	token, key, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "vapid t="), ", k=")
	if key != w.s.Key() {
		t.Error("signed with another key")
	}
	part := strings.Split(token, ".")
	sum, sig := sha256.Sum256([]byte(part[0]+"."+part[1])), raw(t, part[2])
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw(t, key))
	if err != nil || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Errorf("the signature does not hold, %v", err)
	}
	var claims struct {
		Aud string
		Exp int64
	}
	if err := json.Unmarshal(raw(t, part[1]), &claims); err != nil || claims.Aud != w.maker.URL || claims.Exp > w.now.Add(24*time.Hour).Unix() {
		t.Errorf("claims %+v, %v", claims, err)
	}
	// Every message is as long as the next.
	w.s.ToScreen(ctx, "phone", Note{Title: "x"})
	w.s.wg.Wait()
	if len(w.bodies[0]) != len(w.bodies[1]) {
		t.Error("the size tells one message from another")
	}

	// The key outlives a restart, or every screen would have to ask again.
	before := w.s.Key()
	w.open()
	if w.s.Key() != before {
		t.Error("another key after a restart")
	}

	// Not more than is bearable.
	sent := 0
	for range 50 {
		if w.s.ToScreen(ctx, "phone", note) {
			sent++
		}
	}
	if sent != mostHour {
		t.Errorf("told %d times in an hour", sent)
	}
	w.s.wg.Wait()

	// The browser took it back: forgotten.
	w.now, w.answer = w.now.Add(2*time.Hour), http.StatusGone
	w.s.ToScreen(ctx, "phone", note)
	w.s.wg.Wait()
	if on, err := w.s.On(ctx, "phone"); on || err != nil {
		t.Errorf("still on: %v, %v", on, err)
	}
}

func TestWhoGetsNone(t *testing.T) {
	w, b := newWorld(t), newBrowser(t)
	ctx := t.Context()
	if err := w.keep("tablet", "mila", b); !errors.Is(err, ErrKid) {
		t.Errorf("a kid's screen: %v", err)
	}
	// A shared one while a kid has it.
	if err := w.keep("ipad", "sam", b); err != nil {
		t.Fatal(err)
	}
	if err := w.st.SetDeviceProfile(ctx, "ipad", "mila"); err != nil {
		t.Fatal(err)
	}
	if w.s.ToProfile(ctx, "sam", Note{Title: "x"}) != 0 {
		t.Error("told on a shared screen that a kid has now")
	}
	// Only a push service is written to.
	s := &Service{o: Options{Allow: known}, st: w.st}
	for _, to := range []string{"http://fcm.googleapis.com/x", "https://192.0.2.1/x", "https://fcm.googleapis.com.example.org/x", "https://fcm.googleapis.com:8443/x",
		"https://user@fcm.googleapis.com/x", "https://push.apple.com.evil.test/", "https://evilpush.apple.com/", "file:///etc/passwd", ""} {
		if err := s.Keep(context.Background(), store.Push{Screen: "phone", Profile: "sam", Endpoint: to}); !errors.Is(err, ErrAddress) {
			t.Errorf("%q: %v", to, err)
		}
	}
	for _, to := range []string{"https://fcm.googleapis.com/fcm/send/a", "https://web.push.apple.com/b", "https://updates.push.services.mozilla.com/wpush/v2/c"} {
		if u, _ := url.Parse(to); !known(u) {
			t.Errorf("%q refused", to)
		}
	}
}

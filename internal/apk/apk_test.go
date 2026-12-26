package apk

// testdata/app.apk is testdata/AndroidManifest.xml as Android's own tool packs it:
//   aapt2 link -o app.apk --manifest AndroidManifest.xml -I $ANDROID_HOME/platforms/android-36/android.jar

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/app.apk")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheAppIsOfferedByWhatItSays(t *testing.T) {
	dir := t.TempDir()
	shelf := NewShelf(dir, slog.New(slog.DiscardHandler))
	if _, ok := shelf.Offer(); ok {
		t.Fatal("an offer with no file")
	}
	if _, ok := NewShelf("", slog.New(slog.DiscardHandler)).Offer(); ok {
		t.Fatal("an offer with no folder")
	}
	app, path := fixture(t), filepath.Join(dir, FileName)
	put := func(b []byte, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Unix(1_800_000_000, 0)
	put(app[:len(app)/2], at) // somebody is still copying it
	if _, ok := shelf.Offer(); ok {
		t.Fatal("half a file was offered")
	}
	put(app, at.Add(time.Second))
	got, ok := shelf.Offer()
	sum := sha256.Sum256(app)
	if !ok || got.VersionCode != 7 || got.VersionName != "1.2.3-test" || got.Size != int64(len(app)) || got.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("offer: %v %+v", ok, got)
	}
	// It is read once: what is written under the same time and size is not looked at.
	other := bytes.Clone(app)
	other[bytes.LastIndex(other, []byte("PK\x01\x02"))+12] ^= 1 // the time of day a file in it was packed
	put(other, at.Add(time.Second))
	if again, ok := shelf.Offer(); !ok || again.SHA256 != got.SHA256 {
		t.Error("an unchanged file was read again")
	}
	put(other, at.Add(2*time.Second))
	if again, ok := shelf.Offer(); !ok || again.SHA256 == got.SHA256 {
		t.Error("a changed file was not read")
	}
	f, info, ok := shelf.Open()
	if !ok {
		t.Fatal("nothing to open")
	}
	defer f.Close()
	if body, err := io.ReadAll(f); err != nil || !bytes.Equal(body, other) || info.Size != int64(len(other)) {
		t.Errorf("the file as it is offered: %d bytes, %v", len(body), err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := shelf.Offer(); ok {
		t.Error("an offer of a file that was taken away")
	}
}

func manifestOf(t *testing.T, app []byte) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(app), int64(len(app)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("AndroidManifest.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A file anybody could have made must not bring the server down.
func TestADamagedManifestIsRefused(t *testing.T) {
	m := manifestOf(t, fixture(t))
	for n := range len(m) {
		_, _, _ = version(m[:n]) // no panic
	}
	for at := range m {
		for _, v := range []byte{0, 1, 0x7f, 0xff} {
			b := bytes.Clone(m)
			b[at] = v
			_, _, _ = version(b)
		}
		if at+4 <= len(m) {
			b := bytes.Clone(m)
			binary.LittleEndian.PutUint32(b[at:], 0xfffffff0)
			_, _, _ = version(b)
		}
	}
	for _, not := range [][]byte{nil, []byte("<manifest/>"), make([]byte, 64)} {
		if _, _, err := version(not); err == nil {
			t.Errorf("%q was read", not)
		}
	}
}

func TestAPoolOfUTF8(t *testing.T) {
	// Some tools write the strings as UTF-8: a length in letters, a length in bytes, the bytes.
	var pool bytes.Buffer
	for _, v := range []uint32{0x001c0001, 0, 2, 0, 0x100, 36, 0, 0, 6} {
		_ = binary.Write(&pool, binary.LittleEndian, v)
	}
	pool.WriteString("\x03\x03a.b\x00\x04\x05caf\xc3\xa9\x00")
	b := pool.Bytes()
	if a, c := str(b, 0), str(b, 1); a != "a.b" || c != "café" {
		t.Errorf("%q %q", a, c)
	}
	if str(b, 2) != "" {
		t.Error("a string that is not there")
	}
}

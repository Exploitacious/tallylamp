package api

import (
	"strings"
	"testing"
)

// What a screen writes down keeps what happened and loses what would open something or say where it is.
func TestScrubTakesOutAddressesAndLogins(t *testing.T) {
	secrets := []string{"canaryuser", "canary-pass", "tv.example.org", "ab"}
	for in, gone := range map[string][]string{
		"GET http://engine.test:9191/live/bob/hunter2/12.ts failed": {"engine.test", "bob", "hunter2"},
		"open rtsp://10.1.2.3/stream":                               {"10.1.2.3"},
		"path /movie/alice/s3cretvalue/99.mkv not found":            {"alice", "s3cretvalue"},
		"url /m/Zm9vYmFyYmF6cXV4MTIz/index.m3u8":                    {"Zm9vYmFyYmF6cXV4MTIz"},
		"username=alice&password=hunter2&x=1":                       {"alice", "hunter2"},
		`{"token": "abc123def", "access_token":"zzz999"}`:           {"abc123def", "zzz999"},
		"Authorization: Bearer lamp_abcdefghijklmnop":               {"lamp_abcdefghijklmnop"},
		"Cookie: tallylamp_session=s0m3s3ss10n; other=1":            {"s0m3s3ss10n"},
		"PIN=4821 typed": {"4821"},
		"connected to 192.168.1.20:9292 from fe80::a1b2:c3d4%wlan0":     {"192.168.1.20", "fe80::a1b2"},
		"mac aa:bb:cc:dd:ee:ff joined":                                  {"aa:bb:cc:dd:ee:ff"},
		"2001:db8:85a3:0:0:8a2e:370:7334 refused":                       {"2001:db8"},
		"account someone@example.com signed in":                         {"someone@example.com"},
		"Unable to resolve host \"secret-panel.weird-tld\": no address": {"secret-panel"},
		"Failed to connect to streams.provider.xyz:8080 after 3 tries":  {"streams.provider.xyz", "8080"},
		"nas.local answered":                                            {"nas.local"},
		"login CanaryUser with Canary-Pass at TV.example.org":           {"CanaryUser", "Canary-Pass", "example.org"},
		"session 9f8e7d6c5b4a39281706f5e4d3c2b1a0 and more":             {"9f8e7d6c5b4a39281706f5e4d3c2b1a0"},
	} {
		got := scrub(in, secrets)
		for _, word := range gone {
			if strings.Contains(strings.ToLower(got), strings.ToLower(word)) {
				t.Errorf("%q is still in %q", word, got)
			}
		}
	}
	// An address in brackets goes as a whole, and leaves no half of the brackets behind.
	for in, want := range map[string]string{
		"at http://[2001:db8::1]:80/x now":                         "at [address] now",
		"at http://user:pw@tv.example.org/live/a/b/1031.ts failed": "at [address] failed",
		"[http://engine.test/x] refused":                           "[[address]] refused",
	} {
		if got := scrub(in, secrets); got != want {
			t.Errorf("%q reads %q, want %q", in, got, want)
		}
	}
	// What says what happened stays.
	for _, keep := range []string{
		"12:34:56.789 E/ExoPlayerImplInternal: Playback error",
		"java.io.IOException: unexpected end of stream",
		"at androidx.media3.exoplayer.hls.HlsMediaPeriod.continueLoading(HlsMediaPeriod.java:123)",
		"at io.github.exploitacious.tallylamp.tv.PlayerView.show(PlayerView.kt:88)",
		"dropped 14 frames in 2000 ms, decoder OMX.Nvidia.h264.decode",
		"codec video/hevc 3840x2160@59.94 error code: 4003 key=DPAD_UP",
		"version 0.2.0 build 41, ab",
		"channel c:us:meridian-news tuned in 812 ms",
	} {
		if got := scrub(keep, secrets); got != keep {
			t.Errorf("changed:\n %q\n %q", keep, got)
		}
	}
}

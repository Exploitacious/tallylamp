package config

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, env map[string]string, args ...string) (Config, error) {
	t.Helper()
	c, _, err := Load(args, func(k string) string { return env[k] }, io.Discard)
	return c, err
}

func TestDefaults(t *testing.T) {
	c, err := load(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9292" || c.BasePath != "/" || c.Password != "" || c.Engine != (Engine{}) || c.PublicURL != nil || len(c.TrustedProxies) != 0 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

// The TV app is offered from a folder next to the data, unless another one is named.
func TestTheAppFolder(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{nil, filepath.Join("data", "app")},
		{map[string]string{"TALLYLAMP_DATA": "/srv/lamp"}, filepath.Join("/srv/lamp", "app")},
		{map[string]string{"TALLYLAMP_DATA": "/srv/lamp", "TALLYLAMP_APP_DIR": "/srv/builds"}, "/srv/builds"},
	} {
		got, err := load(t, c.env)
		if err != nil || got.AppDir != c.want {
			t.Errorf("%v: %q, want %q (%v)", c.env, got.AppDir, c.want, err)
		}
	}
}

func TestFlagsBeatEnvironmentAndBasePathFollowsPublicURL(t *testing.T) {
	c, err := load(t, map[string]string{
		"TALLYLAMP_LISTEN":          "127.0.0.1:1",
		"TALLYLAMP_PUBLIC_URL":      "https://tv.example.net/lamp",
		"TALLYLAMP_TRUSTED_PROXIES": "10.0.0.2, fd00::/8",
	}, "-listen", ":2")
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":2" || c.BasePath != "/lamp/" || len(c.TrustedProxies) != 2 || c.TrustedProxies[0].Bits() != 32 {
		t.Fatalf("got %+v", c)
	}
}

func TestRefusals(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"no port":          {"TALLYLAMP_LISTEN": "localhost"},
		"log level":        {"TALLYLAMP_LOG_LEVEL": "loud"},
		"proxy":            {"TALLYLAMP_TRUSTED_PROXIES": "nginx"},
		"host with port":   {"TALLYLAMP_HOSTS": "tv:80"},
		"public scheme":    {"TALLYLAMP_PUBLIC_URL": "ftp://tv"},
		"public userinfo":  {"TALLYLAMP_PUBLIC_URL": "https://a:hunter22@tv"},
		"dot segment":      {"TALLYLAMP_BASE_PATH": "/a/../b"},
		"base disagrees":   {"TALLYLAMP_BASE_PATH": "/x", "TALLYLAMP_PUBLIC_URL": "https://tv/y"},
		"bad admin":        {"TALLYLAMP_ENGINE_ADMIN_URL": "https://a:hunter22@engine"},
		"short password":   {"TALLYLAMP_PASSWORD": "short", "TALLYLAMP_SOURCE_URL": "http://engine", "TALLYLAMP_SOURCE_USERNAME": "u", "TALLYLAMP_SOURCE_PASSWORD": "p"},
		"bad source":       {"TALLYLAMP_PASSWORD": "longenough", "TALLYLAMP_SOURCE_URL": "engine:9191", "TALLYLAMP_SOURCE_USERNAME": "u", "TALLYLAMP_SOURCE_PASSWORD": "p"},
		"missing the file": {"TALLYLAMP_PASSWORD_FILE": "/no/such/file"},
		"a length":         {"TALLYLAMP_LENGTHS": "Tin Harbor=90-80"},
	} {
		if _, err := load(t, env); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "hunter22") {
			t.Errorf("%s: the error repeats a password: %v", name, err)
		}
	}
}

func TestLengthsStandInByName(t *testing.T) {
	c, err := load(t, map[string]string{"TALLYLAMP_LENGTHS": "Tin Harbor=48; Copper Meridian =144-190;"})
	if err != nil || !maps.Equal(c.Lengths, Lengths{"tin harbor": {48, 48}, "copper meridian": {144, 190}}) {
		t.Fatalf("%v %v", c.Lengths, err)
	}
}

func TestUnattendedReadsSecretFiles(t *testing.T) {
	f := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(f, []byte("from a file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := load(t, map[string]string{"TALLYLAMP_PASSWORD_FILE": f, "TALLYLAMP_SOURCE_URL": "http://engine:9191",
		"TALLYLAMP_SOURCE_USERNAME": "viewer", "TALLYLAMP_SOURCE_PASSWORD_FILE": f})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := c.CanSetUp(); !ok || err != nil || c.Password != "from a file" || c.Engine.Password != "from a file" {
		t.Fatalf("got %+v, %v, %v", c, ok, err)
	}
}

// A new house needs all of it or nothing; the TV's login alone is for one that is there.
func TestWhatSetsAHouseUp(t *testing.T) {
	full := map[string]string{"TALLYLAMP_PASSWORD": "longenough", "TALLYLAMP_SOURCE_URL": "http://engine", "TALLYLAMP_SOURCE_USERNAME": "u", "TALLYLAMP_SOURCE_PASSWORD": "p"}
	without := func(name string) map[string]string {
		m := maps.Clone(full)
		delete(m, name)
		return m
	}
	for name, tc := range map[string]struct {
		env     map[string]string
		ok, bad bool
	}{
		"nothing":        {nil, false, false},
		"all of it":      {full, true, false},
		"only the TV":    {map[string]string{"TALLYLAMP_TV_USERNAME": "tv", "TALLYLAMP_TV_PASSWORD": "tv"}, false, false},
		"no source":      {without("TALLYLAMP_SOURCE_URL"), false, true},
		"no login":       {without("TALLYLAMP_SOURCE_PASSWORD"), false, true},
		"no password":    {without("TALLYLAMP_PASSWORD"), false, true},
		"password alone": {map[string]string{"TALLYLAMP_PASSWORD": "longenough"}, false, true},
	} {
		c, err := load(t, tc.env)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if ok, err := c.CanSetUp(); ok != tc.ok || (err != nil) != tc.bad {
			t.Errorf("%s: %v, %v", name, ok, err)
		}
	}
}

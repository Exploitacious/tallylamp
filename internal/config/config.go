// Package config reads the server's settings from flags and TALLYLAMP_*
// environment variables. Secrets are read from the environment (or a file it
// names) only: a flag would show in the process list.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MinPassword is the shortest household password accepted anywhere.
const MinPassword = 8

// Config is everything the server is told at start.
type Config struct {
	Listen         string         // host:port
	DataDir        string         // database, artwork cache, exports
	MediaDir       string         // reel, films, recordings
	AppDir         string         // the TV app to give (tallylamp.apk); "app" in DataDir by default
	BasePath       string         // "/" or "/tv/": always slashed at both ends
	PublicURL      *url.URL       // nil when unset
	Hosts          []string       // extra names the server answers to
	TrustedProxies []netip.Prefix // whose X-Forwarded-* headers count
	HouseNets      []netip.Prefix // empty: private ranges are the house
	LogLevel       slog.Level
	Demo           bool
	GPU            string // render node for converting video; empty: the processor does it
	Password       string // the household's; empty: whatever was chosen on the setup screen
	Profile        string // the first adult's name, for a house that is not set up yet
	Engine         Engine
	Provider       Provider
	Ear            Ear
	Services       Services
	Lengths        Lengths
	// TestStillAfter (TALLYLAMP_TEST_STILL_AFTER, a duration such as 5s) is for the browser tests only: a screen that
	// would be asked "Still watching?" after hours is asked after this long. It has no place in a household.
	TestStillAfter time.Duration
}

// Services are stand-ins for the services the house can use, for tests: the addresses are trusted
// wherever they lead. Empty, as they always are outside a test, means the real ones.
type Services struct{ SubtitlesURL, TraktURL string }

// Lengths stand in for the table of film lengths, for the tests and the demo, whose films are
// invented: by name in small letters, the shortest and the longest cut in minutes. With any, the
// table is not asked at all.
type Lengths map[string][2]int

// lengths reads "Name=90;Other Name=144-190".
func lengths(s string) (Lengths, error) {
	out := Lengths{}
	for _, part := range strings.Split(s, ";") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		name, minutes, ok := strings.Cut(part, "=")
		a, b, two := strings.Cut(minutes, "-")
		if !two {
			b = a
		}
		least, errA := strconv.Atoi(strings.TrimSpace(a))
		most, errB := strconv.Atoi(strings.TrimSpace(b))
		if !ok || errA != nil || errB != nil || least <= 0 || most < least {
			return nil, fmt.Errorf("TALLYLAMP_LENGTHS needs Name=minutes, not %q.", part)
		}
		out[strings.ToLower(strings.TrimSpace(name))] = [2]int{least, most}
	}
	return out, nil
}

// Ear are the programs films are listened to with: hear (hear/), its model and tesseract. The
// container image sets them; with one of them empty no film is listened to.
type Ear struct{ Hear, Model, Tesseract string }

// Engine is what the environment says about the connection to the engine. What is set
// here wins at every start over what was saved in Settings, and can't be changed there.
type Engine struct {
	URL        string
	Username   string
	Password   string
	AdminURL   string
	AdminKey   string
	TVUsername string
	TVPassword string
}

// Provider is the provider's own address and login, for one thing: asking what is in its files. An
// engine like Dispatcharr joins the copies of a film it is asked about. No stream is ever
// opened with them, and they are never shown or saved.
type Provider struct{ URL, Username, Password string }

// Var is one of the engine's settings in the environment.
type Var struct {
	Name  string // TALLYLAMP_...
	Field string // what the API calls it
	Value string
}

// Vars are all of them, set or not.
func (e Engine) Vars() []Var {
	return []Var{
		{"TALLYLAMP_SOURCE_URL", "url", e.URL},
		{"TALLYLAMP_SOURCE_USERNAME", "username", e.Username},
		{"TALLYLAMP_SOURCE_PASSWORD", "password", e.Password},
		{"TALLYLAMP_ENGINE_ADMIN_URL", "adminUrl", e.AdminURL},
		{"TALLYLAMP_ENGINE_ADMIN_KEY", "adminKey", e.AdminKey},
		{"TALLYLAMP_TV_USERNAME", "tvUsername", e.TVUsername},
		{"TALLYLAMP_TV_PASSWORD", "tvPassword", e.TVPassword},
	}
}

// CanSetUp says whether the environment is meant to set the house up, on its first start,
// and whether it says enough for that.
func (c Config) CanSetUp() (bool, error) {
	need := []string{c.Password, c.Engine.URL, c.Engine.Username, c.Engine.Password}
	if c.Password == "" && c.Engine.URL == "" {
		return false, nil
	}
	if slices.Contains(need, "") {
		return false, errors.New("Unattended setup needs TALLYLAMP_PASSWORD, TALLYLAMP_SOURCE_URL, TALLYLAMP_SOURCE_USERNAME and TALLYLAMP_SOURCE_PASSWORD. Set all four, or none to use the setup screen.")
	}
	return true, nil
}

// Load reads args (without the program name) over the environment. Flags win.
// usage receives the help text when args ask for it.
func Load(args []string, getenv func(string) string, usage io.Writer) (Config, []string, error) {
	env := func(name, def string) string {
		if v := strings.TrimSpace(getenv("TALLYLAMP_" + name)); v != "" {
			return v
		}
		return def
	}
	fs := flag.NewFlagSet("tallylamp", flag.ContinueOnError)
	fs.SetOutput(usage)
	var (
		listen  = fs.String("listen", env("LISTEN", ":9292"), "address to listen on (TALLYLAMP_LISTEN)")
		data    = fs.String("data", env("DATA", "./data"), "database and cache directory (TALLYLAMP_DATA)")
		media   = fs.String("media", env("MEDIA", "./media"), "live TV buffer, movie and recording folder (TALLYLAMP_MEDIA)")
		appDir  = fs.String("app-dir", env("APP_DIR", ""), "folder with tallylamp.apk, the TV app to give; \"app\" in the data directory when empty (TALLYLAMP_APP_DIR)")
		base    = fs.String("base-path", env("BASE_PATH", ""), "path the app is served under (TALLYLAMP_BASE_PATH)")
		public  = fs.String("public-url", env("PUBLIC_URL", ""), "address people type, such as https://tv.example.net (TALLYLAMP_PUBLIC_URL)")
		hosts   = fs.String("hosts", env("HOSTS", ""), "extra host names to answer to, comma separated (TALLYLAMP_HOSTS)")
		proxies = fs.String("trusted-proxies", env("TRUSTED_PROXIES", ""), "proxy addresses or CIDRs whose forwarded headers count (TALLYLAMP_TRUSTED_PROXIES)")
		nets    = fs.String("house-nets", env("HOUSE_NETS", ""), "CIDRs that count as your home network; default is private ranges (TALLYLAMP_HOUSE_NETS)")
		level   = fs.String("log-level", env("LOG_LEVEL", "info"), "debug, info, warn or error (TALLYLAMP_LOG_LEVEL)")
		gpu     = fs.String("gpu", env("GPU", ""), "render node for converting video, such as /dev/dri/renderD128; found by itself when empty, \"none\" to do without (TALLYLAMP_GPU)")
		demo    = fs.Bool("demo", truthy(env("DEMO", "")), "mark this install as a demo (TALLYLAMP_DEMO)")
	)
	if err := fs.Parse(args); err != nil {
		return Config{}, nil, err
	}

	c := Config{Listen: *listen, DataDir: *data, MediaDir: *media, Demo: *demo, GPU: renderNode(*gpu),
		Ear: Ear{Hear: env("HEAR", ""), Model: env("HEAR_MODEL", ""), Tesseract: env("TESSERACT", "")}}
	c.Services = Services{SubtitlesURL: env("OPENSUBTITLES_URL", ""), TraktURL: env("TRAKT_URL", "")}
	if v := env("TEST_STILL_AFTER", ""); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return Config{}, nil, errors.New("TALLYLAMP_TEST_STILL_AFTER is for the tests and takes a duration such as 5s.")
		}
		c.TestStillAfter = d
	}
	for name, at := range map[string]string{"OPENSUBTITLES_URL": c.Services.SubtitlesURL, "TRAKT_URL": c.Services.TraktURL} {
		if at != "" {
			if _, err := HTTPURL(at); err != nil {
				return Config{}, nil, fmt.Errorf("TALLYLAMP_%s %w", name, err)
			}
		}
	}
	stated, err := lengths(env("LENGTHS", ""))
	if err != nil {
		return Config{}, nil, err
	}
	c.Lengths = stated
	c.AppDir = *appDir
	if c.AppDir == "" {
		c.AppDir = filepath.Join(c.DataDir, "app")
	}
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if _, port, err := net.SplitHostPort(c.Listen); err != nil || port == "" {
		fail("The listen address %q needs a port, such as :9292 or 127.0.0.1:9292.", c.Listen)
	}
	if c.DataDir == "" || c.MediaDir == "" {
		fail("The data and media directories can't be empty.")
	}
	if err := c.LogLevel.UnmarshalText([]byte(*level)); err != nil {
		fail("The log level %q isn't one of debug, info, warn or error.", *level)
	}
	for _, h := range list(*hosts) {
		h = strings.ToLower(strings.TrimSuffix(h, "."))
		if strings.ContainsAny(h, "/ :") {
			fail("The host name %q should be a name only, without a scheme, port or path.", h)
			continue
		}
		c.Hosts = append(c.Hosts, h)
	}
	if c.TrustedProxies, err = prefixes(*proxies); err != nil {
		fail("Trusted proxies: %w", err)
	}
	if c.HouseNets, err = prefixes(*nets); err != nil {
		fail("Home networks: %w", err)
	}

	if *public != "" {
		u, err := HTTPURL(*public)
		if err != nil {
			fail("The public URL %w", err)
		} else {
			c.PublicURL = u
		}
	}
	basePath := *base
	if c.PublicURL != nil && c.PublicURL.Path != "" && c.PublicURL.Path != "/" {
		fromURL, err := cleanBase(c.PublicURL.Path)
		if basePath == "" {
			basePath = c.PublicURL.Path
		} else if mine, mineErr := cleanBase(basePath); err == nil && mineErr == nil && mine != fromURL {
			fail("The base path %q and the public URL's path %q disagree.", basePath, c.PublicURL.Path)
		}
	}
	if c.BasePath, err = cleanBase(basePath); err != nil {
		fail("The base path %w", err)
	}

	if err := c.household(env, getenv); err != nil {
		errs = append(errs, err)
	}
	return c, fs.Args(), errors.Join(errs...)
}

// household reads the password, the first person's name and the engine's connection.
func (c *Config) household(env func(string, string) string, getenv func(string) string) error {
	var errs []error
	secret := func(name string) string {
		path := strings.TrimSpace(getenv("TALLYLAMP_" + name + "_FILE"))
		if path == "" {
			return getenv("TALLYLAMP_" + name)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("Can't read TALLYLAMP_%s_FILE: %w", name, err))
		}
		return strings.TrimRight(string(b), "\r\n")
	}
	c.Password, c.Profile = secret("PASSWORD"), env("PROFILE", "")
	c.Engine = Engine{
		URL:        strings.TrimRight(env("SOURCE_URL", ""), "/"),
		Username:   env("SOURCE_USERNAME", ""),
		Password:   secret("SOURCE_PASSWORD"),
		AdminURL:   strings.TrimRight(env("ENGINE_ADMIN_URL", ""), "/"),
		AdminKey:   strings.TrimSpace(secret("ENGINE_ADMIN_KEY")),
		TVUsername: env("TV_USERNAME", ""),
		TVPassword: secret("TV_PASSWORD"),
	}
	c.Provider = Provider{strings.TrimRight(env("PROVIDER_URL", ""), "/"), env("PROVIDER_USERNAME", ""), secret("PROVIDER_PASSWORD")}
	if c.Password != "" && len(c.Password) < MinPassword {
		errs = append(errs, fmt.Errorf("TALLYLAMP_PASSWORD needs at least %d characters.", MinPassword))
	}
	for name, at := range map[string]string{"SOURCE_URL": c.Engine.URL, "ENGINE_ADMIN_URL": c.Engine.AdminURL, "PROVIDER_URL": c.Provider.URL} {
		if at == "" {
			continue
		}
		if _, err := HTTPURL(at); err != nil {
			errs = append(errs, fmt.Errorf("TALLYLAMP_%s %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// HTTPURL parses an address a person typed: http or https, with a host and
// without credentials, query or fragment. The error never repeats the input,
// which may carry a password; it completes a sentence such as "The URL ...".
func HTTPURL(s string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "":
		return nil, errors.New("needs to start with http:// or https:// and name a host.")
	case u.User != nil:
		return nil, errors.New("can't include a username or password. Use their own fields.")
	case u.RawQuery != "" || u.Fragment != "":
		return nil, errors.New("can't include a ? or # part.")
	}
	return u, nil
}

var segment = regexp.MustCompile(`^[A-Za-z0-9_~-][A-Za-z0-9._~-]*$`)

func cleanBase(p string) (string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "/", nil
	}
	for _, s := range strings.Split(p, "/") {
		if !segment.MatchString(s) {
			return "/", fmt.Errorf("%q can only hold letters, digits, dots, dashes and slashes.", p)
		}
	}
	return "/" + p + "/", nil
}

func list(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}

func prefixes(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range list(s) {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			addr, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("%q isn't an address or a CIDR such as 192.168.1.0/24.", item)
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// renderNode is the graphics card to use: the one named, or the first there is.
func renderNode(name string) string {
	switch name {
	case "none":
		return ""
	case "":
		nodes, _ := filepath.Glob("/dev/dri/renderD*") // the pattern is good
		if len(nodes) > 0 {
			return nodes[0]
		}
		return ""
	}
	return name
}

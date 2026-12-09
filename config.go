// config.go: reads .env into Config; USERS holds the .env administrators.

package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// User is one account defined in USERS.
type User struct {
	Name     string
	Pass     string // .env users: plain password from .env
	Hash     string // database users: PBKDF2 hash
	Admin    bool
	All      bool            // may see every library (subject to each library's "who can see it")
	Libs     map[string]bool // otherwise: the library slugs this user may see
	Source   string          // env | db
	Disabled bool
	Created  time.Time
	LastSeen time.Time
}

// SeedLibrary is a library from LIBRARIES in .env, only used to fill an empty database.
type SeedLibrary struct {
	Slug, Name, Kind string
	Paths            []string
}

type Config struct {
	Listen        string
	DatabaseURL   string
	DataDir       string
	MediaRoots    []string
	SeedLibraries []SeedLibrary
	Users         map[string]*User
	APIKey        string
	WebhookURL    string
	SessionSecret []byte
	HWAccel       string // qsv | vaapi | v4l2m2m | none
	RenderDevice  string
	FFmpeg        string
	FFprobe       string
	ThumbWorkers  int
	ProbeWorkers  int
	MaxTranscodes int
	TranscodeDir  string
	PluginsDir    string
	TrashDays     int
	CookieSecure  bool
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	v := env(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func validKind(k string) bool { return k == "albums" || k == "videos" || k == "photos" }

func loadConfig() (*Config, error) {
	c := &Config{
		Listen:        env("LISTEN", ":8080"),
		DataDir:       env("DATA_DIR", "/data"),
		APIKey:        env("API_KEY", ""),
		WebhookURL:    env("HA_WEBHOOK_URL", ""),
		HWAccel:       strings.ToLower(env("HWACCEL", "none")),
		RenderDevice:  env("RENDER_DEVICE", "/dev/dri/renderD128"),
		FFmpeg:        env("FFMPEG_PATH", "ffmpeg"),
		FFprobe:       env("FFPROBE_PATH", "ffprobe"),
		ThumbWorkers:  envInt("THUMB_WORKERS", 4),
		ProbeWorkers:  envInt("PROBE_WORKERS", 4),
		MaxTranscodes: envInt("MAX_TRANSCODES", 2),
		TrashDays:     envInt("TRASH_DAYS", 30),
		CookieSecure:  env("COOKIE_SECURE", "false") == "true",
	}

	if n := envInt("THUMB_SIZE", 400); n >= 120 && n <= 1200 {
		thumbMax = n
	}
	if q := envInt("THUMB_QUALITY", 72); q >= 30 && q <= 95 {
		thumbQuality = q
	}
	if f := strings.ToLower(env("THUMB_FORMAT", "webp")); f == "jpeg" || f == "jpg" {
		thumbFormat = "jpeg"
	} else {
		thumbFormat = "webp"
	}

	c.TranscodeDir = env("TRANSCODE_DIR", filepath.Join(c.DataDir, "transcode"))
	c.PluginsDir = env("PLUGINS_DIR", "/plugins")

	c.DatabaseURL = env("DATABASE_URL", "")
	if c.DatabaseURL == "" {
		c.DatabaseURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
			env("POSTGRES_USER", "atrium") /* default kept so existing databases keep working */, env("POSTGRES_PASSWORD", "atrium"),
			env("POSTGRES_HOST", "db"), env("POSTGRES_PORT", "5432"), env("POSTGRES_DB", "atrium"))
	}

	// MEDIA_ROOTS: folders inside the container that the library manager may use.
	for _, r := range strings.FieldsFunc(env("MEDIA_ROOTS", "/media"), func(r rune) bool { return r == ',' || r == ';' }) {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !filepath.IsAbs(r) {
			// "03-Sorted" means /media/03-Sorted
			r = filepath.Join("/media", r)
		}
		c.MediaRoots = append(c.MediaRoots, filepath.Clean(r))
	}

	// Optional seed: LIBRARIES=slug|Name|kind|/path1,/path2;...
	for _, part := range splitList(env("LIBRARIES", "")) {
		f := strings.Split(part, "|")
		if len(f) != 4 {
			return nil, fmt.Errorf("LIBRARIES entry %q must be slug|Name|kind|/path[,/path2]", part)
		}
		l := SeedLibrary{Slug: slugify(f[0]), Name: strings.TrimSpace(f[1]), Kind: strings.ToLower(strings.TrimSpace(f[2]))}
		if !validKind(l.Kind) {
			return nil, fmt.Errorf("library %q: kind must be albums, videos or photos", l.Slug)
		}
		for _, p := range strings.Split(f[3], ",") {
			if p = strings.TrimSpace(p); p != "" {
				l.Paths = append(l.Paths, filepath.Clean(p))
			}
		}
		c.SeedLibraries = append(c.SeedLibraries, l)
	}

	// USERS: administrators only. Format name:password;...  (the older
	// name:role:libs:password form is still accepted; role and libs are ignored).
	// Everyone else is managed on Admin → Users.
	c.Users = map[string]*User{}
	usersRaw := env("USERS", "")
	if usersRaw == "" {
		return nil, fmt.Errorf("USERS is empty: define at least one administrator, e.g. USERS=luis:changeme")
	}
	for _, part := range splitList(usersRaw) {
		var name, pass string
		if f := strings.SplitN(part, ":", 4); len(f) == 4 && (strings.EqualFold(f[1], "admin") || strings.EqualFold(f[1], "user")) {
			name, pass = f[0], f[3]
		} else if f := strings.SplitN(part, ":", 2); len(f) == 2 {
			name, pass = f[0], f[1]
		}
		name = strings.TrimSpace(name)
		if name == "" || pass == "" {
			return nil, fmt.Errorf("USERS entry %q must be name:password", part)
		}
		c.Users[strings.ToLower(name)] = &User{Name: name, Pass: pass, Admin: true, All: true, Libs: map[string]bool{}, Source: "env"}
	}

	secret := env("SESSION_SECRET", "")
	if secret == "" {
		secret = loadOrCreateSecret(filepath.Join(c.DataDir, "session.secret"))
	}
	c.SessionSecret = []byte(secret)
	return c, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' }) {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if out == "" {
		out = "library"
	}
	return out
}

func loadOrCreateSecret(path string) string {
	if b, err := os.ReadFile(path); err == nil && len(b) >= 32 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	s := hex.EncodeToString(buf)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(s), 0o600)
	return s
}

// Phos is a lean, self-hosted server for home photos and videos.
//
// Everything runs in this one process: the HTTP API and embedded web app,
// the library scanner and its scheduler, the HLS transcoder and the bin purge.
// See README.md → "Developing Phos" for the architecture and database schema.
//
// main.go: App struct, startup order, routes and static file serving.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

var version = "0.12.0-dev"

type App struct {
	cfg            *Config
	db             *sql.DB
	scanner        *Scanner
	libs           *LibStore
	users          *UserStore
	tasks          *TaskRunner
	transcodeSlots chan struct{}
	hls            *hlsManager
	thumbSlots     chan struct{}
	metrics        *Metrics
	thumbSize      dirSize
	pins           pinStore
}

func contextTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	log.SetFlags(log.LstdFlags)
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	detectWebP(cfg.FFmpeg)
	log.Printf("thumbnails: %s, %d px, quality %d", thumbFormat, thumbMax, thumbQuality)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := openDB(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	if err := seedLibraries(ctx, db, cfg.SeedLibraries); err != nil {
		log.Fatalf("libraries: %v", err)
	}
	users := newUserStore(db, cfg.Users)
	if err := users.Load(ctx); err != nil {
		log.Fatalf("users: %v", err)
	}
	users.LoadEnvPasswords(ctx)
	libs := &LibStore{db: db}
	if err := libs.Load(ctx); err != nil {
		log.Fatalf("libraries: %v", err)
	}
	if err := os.MkdirAll(cfg.DataDir+"/thumbs", 0o755); err != nil {
		log.Fatalf("data dir %s not writable: %v", cfg.DataDir, err)
	}

	slots := cfg.MaxTranscodes
	if slots < 1 {
		slots = 1
	}
	app := &App{cfg: cfg, db: db, libs: libs, users: users, scanner: NewScanner(cfg, db, libs), transcodeSlots: make(chan struct{}, slots), metrics: newMetrics()}
	for _, r := range cfg.MediaRoots {
		if st, err := os.Stat(r); err != nil || !st.IsDir() {
			log.Printf("WARNING: MEDIA_ROOTS folder %s is not visible in the container: check MEDIA_DIR in .env and the volumes in docker-compose.yml", r)
		}
	}
	app.hls = newHLSManager(app)
	ffprobeBin = cfg.FFprobe
	app.tasks = newTaskRunner(app)
	app.scanner.waitFor = app.tasks.LibraryBusy
	app.tasks.Start(ctx)
	app.thumbSlots = make(chan struct{}, 3)
	go app.dbPingLoop(ctx)
	go app.purgeLoop(ctx)
	go app.schedulerLoop(ctx)
	go func() {
		// Refresh per-album counts (photos/videos) without needing a rescan.
		for _, l := range libs.All() {
			if err := app.scanner.finalizeFolders(ctx, l); err != nil {
				log.Printf("refresh counts %s: %v", l.Name, err)
			}
		}
	}()
	if env("SCAN_ON_START", "false") == "true" {
		for _, l := range libs.All() {
			if l.Enabled {
				app.scanner.Enqueue(l.Slug)
			}
		}
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           app.routes(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("Phos %s listening on %s (hwaccel=%s, %d libraries, %d users, media roots %v)", version, cfg.Listen, cfg.HWAccel, len(libs.All()), len(users.All()), cfg.MediaRoots)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()
	<-ctx.Done()
	log.Printf("shutting down")
	app.scanner.Cancel()
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(sctx)
}

func healthcheck() int {
	addr := env("LISTEN", ":8080")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get("http://" + addr + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Fprintln(os.Stderr, "status", resp.StatusCode)
		return 1
	}
	return 0
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.handleHealth)

	mux.HandleFunc("POST /api/v1/login", a.handleLogin)
	mux.HandleFunc("POST /api/v1/logout", a.handleLogout)
	mux.HandleFunc("GET /api/v1/me", a.authed(a.handleMe))
	mux.HandleFunc("POST /api/v1/me/password", a.authed(a.handleMyPassword))
	mux.HandleFunc("PUT /api/v1/me/prefs", a.authed(a.handleMyPrefs))
	mux.HandleFunc("PUT /api/v1/me/pin", a.authed(a.handleSetPin))
	mux.HandleFunc("POST /api/v1/me/unlock", a.authed(a.handleUnlock))
	mux.HandleFunc("POST /api/v1/me/lock", a.authed(a.handleLock))
	mux.HandleFunc("GET /api/v1/admin/users", a.admin(a.handleUsers))
	mux.HandleFunc("POST /api/v1/admin/users", a.admin(a.handleUserCreate))
	mux.HandleFunc("PUT /api/v1/admin/users/{name}", a.admin(a.handleUserUpdate))
	mux.HandleFunc("DELETE /api/v1/admin/users/{name}", a.admin(a.handleUserDelete))

	mux.HandleFunc("GET /api/v1/libraries", a.authed(a.handleLibraries))
	mux.HandleFunc("GET /api/v1/folders/{id}", a.authed(a.handleFolder))
	mux.HandleFunc("POST /api/v1/folders/{id}/shuffle-cover", a.authed(a.handleShuffleCover))
	mux.HandleFunc("GET /api/v1/items", a.authed(a.handleItems))
	mux.HandleFunc("GET /api/v1/letters", a.authed(a.handleLetters))

	mux.HandleFunc("GET /api/v1/media/{id}", a.authed(a.handleMedia))
	mux.HandleFunc("GET /api/v1/media/{id}/thumb", a.userOrKey(a.handleThumb))
	mux.HandleFunc("GET /api/v1/media/{id}/original", a.userOrKey(a.handleOriginal))
	mux.HandleFunc("GET /api/v1/media/{id}/stream", a.userOrKey(a.handleStream))
	mux.HandleFunc("GET /api/v1/media/{id}/hls/{sid}/{file}", a.userOrKey(a.handleHLS))
	mux.HandleFunc("DELETE /api/v1/hls/{sid}", a.userOrKey(a.handleHLSStop))
	mux.HandleFunc("POST /api/v1/media/delete", a.admin(a.handleDelete))
	mux.HandleFunc("POST /api/v1/media/move", a.admin(a.handleMove))
	mux.HandleFunc("POST /api/v1/folders/delete", a.admin(a.handleFolderDelete))
	mux.HandleFunc("GET /api/v1/libraries/{id}/folders", a.authed(a.handleLibraryFolders))
	mux.HandleFunc("PUT /api/v1/folders/{id}/info", a.admin(a.handleFolderInfo))

	mux.HandleFunc("POST /api/v1/favorites", a.authed(a.handleFavorites))

	mux.HandleFunc("GET /api/v1/playlists", a.authed(a.handlePlaylists))
	mux.HandleFunc("POST /api/v1/playlists", a.authed(a.handlePlaylistCreate))
	mux.HandleFunc("GET /api/v1/playlists/{id}", a.authed(a.handlePlaylistGet))
	mux.HandleFunc("PATCH /api/v1/playlists/{id}", a.authed(a.handlePlaylistUpdate))
	mux.HandleFunc("DELETE /api/v1/playlists/{id}", a.authed(a.handlePlaylistDelete))
	mux.HandleFunc("POST /api/v1/playlists/{id}/items", a.authed(a.handlePlaylistItems))

	mux.HandleFunc("GET /api/v1/collections", a.authed(a.handleCollections))
	mux.HandleFunc("POST /api/v1/collections", a.authed(a.handleCollectionCreate))
	mux.HandleFunc("GET /api/v1/collections/{id}", a.authed(a.handleCollectionGet))
	mux.HandleFunc("PATCH /api/v1/collections/{id}", a.authed(a.handleCollectionUpdate))
	mux.HandleFunc("DELETE /api/v1/collections/{id}", a.authed(a.handleCollectionDelete))
	mux.HandleFunc("POST /api/v1/collections/{id}/folders", a.authed(a.handleCollectionFolders))

	mux.HandleFunc("GET /api/v1/scan/status", a.userOrKey(a.handleScanStatus))
	mux.HandleFunc("POST /api/v1/scan/cancel", a.adminOrKey(a.handleScanCancel))
	mux.HandleFunc("POST /api/v1/scan/{slug}", a.adminOrKey(a.handleScanStart))

	mux.HandleFunc("GET /api/v1/admin/libraries", a.admin(a.handleAdminLibraries))
	mux.HandleFunc("PUT /api/v1/admin/scan-schedule", a.admin(a.handleScanSchedule))
	mux.HandleFunc("POST /api/v1/admin/libraries", a.admin(a.handleLibraryCreate))
	mux.HandleFunc("PUT /api/v1/admin/libraries/{id}", a.admin(a.handleLibraryUpdate))
	mux.HandleFunc("DELETE /api/v1/admin/libraries/{id}", a.admin(a.handleLibraryDelete))
	mux.HandleFunc("GET /api/v1/admin/browse", a.admin(a.handleBrowse))
	mux.HandleFunc("GET /api/v1/admin/system", a.admin(a.handleSystem))
	mux.HandleFunc("POST /api/v1/admin/disktest", a.admin(a.handleDiskTest))
	mux.HandleFunc("POST /api/v1/admin/rebuild-thumbs", a.admin(a.handleRebuildThumbs))

	mux.HandleFunc("GET /api/v1/admin/plugins", a.admin(a.handlePlugins))
	mux.HandleFunc("GET /api/v1/admin/tasks", a.admin(a.handleTasks))
	mux.HandleFunc("POST /api/v1/admin/tasks", a.admin(a.handleTaskCreate))
	mux.HandleFunc("GET /api/v1/admin/tasks/{id}", a.admin(a.handleTask))
	mux.HandleFunc("DELETE /api/v1/admin/tasks/{id}", a.admin(a.handleTaskDelete))
	mux.HandleFunc("POST /api/v1/admin/tasks/{id}/actions", a.admin(a.handleTaskActions))
	mux.HandleFunc("GET /api/v1/admin/tasks/{id}/actions/{aid}/preview", a.admin(a.handleReview))
	mux.HandleFunc("GET /api/v1/admin/tasks/{id}/actions/{aid}/hls/{sid}/{file}", a.admin(a.handleReviewHLS))
	mux.HandleFunc("POST /api/v1/admin/tasks/{id}/actions/{aid}/{verb}", a.admin(a.handleReview))
	mux.HandleFunc("POST /api/v1/admin/tasks/{id}/{cmd}", a.admin(a.handleTaskCommand))

	mux.HandleFunc("GET /api/v1/trash", a.admin(a.handleTrashList))
	mux.HandleFunc("GET /api/v1/trash/{id}/thumb", a.admin(a.handleTrashThumb))
	mux.HandleFunc("POST /api/v1/trash/restore", a.admin(a.handleTrashRestore))
	mux.HandleFunc("POST /api/v1/trash/empty", a.admin(a.handleTrashEmpty))

	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	// The asset stamp changes whenever a web file changes, not only with the version
	// number, so a rebuilt dev version never leaves browsers on an old app.js.
	rev := assetRev(static)
	assetRevision = rev
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			jsonErr(w, 404, "not found")
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			// Stamp the version on asset URLs so browsers fetch new files after an update.
			b, err := fs.ReadFile(static, "index.html")
			if err != nil {
				http.Error(w, "index missing", 500)
				return
			}
			html := strings.NewReplacer(`/app.css"`, `/app.css?v=`+rev+`"`, `/app.js"`, `/app.js?v=`+rev+`"`, `/i18n.js"`, `/i18n.js?v=`+rev+`"`).Replace(string(b))
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("X-Accel-Expires", "0") // nginx / Nginx Proxy Manager: never cache the page
			w.Header().Set("Surrogate-Control", "no-store")
			w.Write([]byte(html))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/vendor/") || strings.HasPrefix(r.URL.Path, "/fonts/") || r.URL.Query().Get("v") == rev {
			w.Header().Set("Cache-Control", "public, max-age=604800")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})

	return a.metrics.middleware(a.withUser(a.pinGate(securityHeaders(mux))))
}

// contentSecurityPolicy: the page may only run and load what Phos itself serves. Fonts and
// hls.js are served by Phos too, so nothing comes from another site. 'unsafe-inline' is only
// for style attributes the app sets; scripts stay strict (no inline scripts, no eval).
// blob: is for HLS playback (hls.js feeds the video element and its worker through blob URLs).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' blob:; worker-src 'self' blob:; font-src 'self'; " +
	"connect-src 'self'; manifest-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		// HSTS: once a browser has reached Phos over HTTPS (directly, or through a proxy such as
		// Nginx Proxy Manager that says so in X-Forwarded-Proto), it uses HTTPS for a year.
		// Browsers ignore it on plain HTTP, so a LAN address over http:// is not affected.
		// No includeSubDomains: other sites on the same domain are left alone.
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// assetRevision is the stamp of the web files this server serves (set at start).
var assetRevision string

// assetRev is the version plus a short hash of the web app's files.
func assetRev(static fs.FS) string {
	h := sha256.New()
	for _, f := range []string{"app.js", "app.css", "i18n.js"} {
		if b, err := fs.ReadFile(static, f); err == nil {
			h.Write(b)
		}
	}
	return version + "-" + hex.EncodeToString(h.Sum(nil))[:8]
}

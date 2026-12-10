// api.go: sign-in, /me, libraries, albums, the item grid (filters, paging, A–Z), favourites and playlists.

package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func pathID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func (a *App) libByID(id int) *Library { return a.libs.ByID(id) }

func (a *App) allowedLibIDs(u *User) []int64 {
	ids := []int64{}
	for _, l := range a.libs.All() {
		if canSee(u, l) {
			ids = append(ids, int64(l.ID))
		}
	}
	return ids
}

// ---------- auth ----------

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct{ Username, Password string }
	if err := readJSON(r, &body); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	u := a.checkPassword(body.Username, body.Password)
	if u == nil {
		time.Sleep(500 * time.Millisecond)
		jsonErr(w, 401, "wrong username or password")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.makeToken(u), Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.CookieSecure, MaxAge: int(sessionTTL.Seconds())})
	if p := a.pinFor(u.Name); p.hash != "" {
		a.setUnlock(w, u, p) // the password opens the PIN lock too
		a.pins.mu.Lock()
		delete(a.pins.fails, strings.ToLower(u.Name))
		a.pins.mu.Unlock()
	}
	writeJSON(w, 200, a.meJSON(u))
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	clearUnlock(w)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) meJSON(u *User) map[string]any {
	var lang string
	a.db.QueryRow(`SELECT lang FROM user_prefs WHERE user_key = lower($1)`, u.Name).Scan(&lang)
	p := a.pinFor(u.Name)
	return map[string]any{"pin": p.hash != "", "pin_len": p.length, "lock_minutes": p.minutes, "name": u.Name, "admin": u.Admin, "source": u.Source, "hwaccel": a.cfg.HWAccel, "trash_days": a.cfg.TrashDays, "version": version, "rev": assetRevision,
		"thumb_rev": fmt.Sprintf("%s%d-%d", thumbFormat, thumbMax, thumbQuality), "lang": lang}
}

// Languages the interface is translated into ("" = follow the browser).
var uiLangs = map[string]bool{"": true, "en-GB": true, "pt-PT": true}

// PUT /api/v1/me/prefs {lang}
func (a *App) handleMyPrefs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Lang string `json:"lang"`
	}
	if err := readJSON(r, &body); err != nil || !uiLangs[body.Lang] {
		jsonErr(w, 400, "unknown language")
		return
	}
	u := currentUser(r)
	if _, err := a.db.Exec(`INSERT INTO user_prefs (user_key, lang) VALUES (lower($1), $2)
		ON CONFLICT (user_key) DO UPDATE SET lang = EXCLUDED.lang, updated_at = now()`, u.Name, body.Lang); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, a.meJSON(u))
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m := a.meJSON(u)
	if p := a.pinFor(u.Name); p.hash != "" {
		m["locked"] = !a.unlocked(r, u, p)
	}
	writeJSON(w, 200, m)
}

// ---------- libraries & folders ----------

func (a *App) handleLibraries(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	out := []map[string]any{}
	for _, l := range a.libs.All() {
		if !canSee(u, l) {
			continue
		}
		item := map[string]any{"id": l.ID, "slug": l.Slug, "name": l.Name, "kind": l.Kind}
		var rootID sql.NullInt64
		var total, photos, videos sql.NullInt64
		var cover sql.NullInt64
		a.db.QueryRow(`SELECT id, total_count, cover_media_id, total_photos, total_videos FROM folders WHERE library_id=$1 AND path_id=0 AND rel_path=''`, l.ID).Scan(&rootID, &total, &cover, &photos, &videos)
		item["root_folder_id"] = nullInt(rootID)
		item["count"] = total.Int64
		item["photos"] = photos.Int64
		item["videos"] = videos.Int64
		item["cover_id"] = nullInt(cover)
		if l.LastScanAt != nil {
			item["last_scan_at"] = l.LastScanAt
		}
		out = append(out, item)
	}
	writeJSON(w, 200, out)
}

func nullInt(n sql.NullInt64) any {
	if n.Valid {
		return n.Int64
	}
	return nil
}

func (a *App) handleFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r, "id")
	var libID int
	var name, title, location, desc, rel string
	var year sql.NullInt64
	var tags []string
	var total, direct int
	var cover sql.NullInt64
	var folderPathID int64
	err := a.db.QueryRow(`SELECT library_id, name, title, year, location, tags, description, total_count, direct_count, cover_media_id, rel_path, path_id
		FROM folders WHERE id=$1`, id).Scan(&libID, &name, &title, &year, &location, pq.Array(&tags), &desc, &total, &direct, &cover, &rel, &folderPathID)
	if err != nil {
		jsonErr(w, 404, "folder not found")
		return
	}
	lib := a.libByID(libID)
	if lib == nil || !canSee(u, lib) {
		jsonErr(w, 404, "folder not found")
		return
	}
	// Breadcrumbs (root first).
	crumbs := []map[string]any{}
	rows, err := a.db.Query(`WITH RECURSIVE up AS (
		SELECT id, parent_id, name, title, CASE WHEN path_id=0 THEN '' ELSE 'x' END AS kind, 0 AS depth FROM folders WHERE id=$1
		UNION ALL SELECT f.id, f.parent_id, f.name, f.title, CASE WHEN f.path_id=0 THEN '' ELSE 'x' END, up.depth+1 FROM folders f JOIN up ON f.id = up.parent_id
	) SELECT id, name, title, kind FROM up ORDER BY depth DESC`, id)
	if err == nil {
		for rows.Next() {
			var cid int64
			var cn, ct, cr string
			rows.Scan(&cid, &cn, &ct, &cr)
			display := cn
			if ct != "" {
				display = ct
			}
			if cr == "" {
				display = lib.Name
			}
			crumbs = append(crumbs, map[string]any{"id": cid, "name": display})
		}
		rows.Close()
	}
	children := []map[string]any{}
	rows, err = a.db.Query(`SELECT id, name, title, year, total_count, cover_media_id, total_photos, total_videos FROM folders WHERE parent_id=$1 AND total_count > 0 ORDER BY sort_name`, id)
	if err == nil {
		for rows.Next() {
			var cid int64
			var cn, ct string
			var cy sql.NullInt64
			var cc int
			var ccover sql.NullInt64
			var cp, cv int
			rows.Scan(&cid, &cn, &ct, &cy, &cc, &ccover, &cp, &cv)
			display := cn
			if ct != "" {
				display = ct
			}
			children = append(children, map[string]any{"id": cid, "name": display, "year": nullInt(cy), "count": cc, "photos": cp, "videos": cv, "cover_id": nullInt(ccover)})
		}
		rows.Close()
	}
	display := name
	if title != "" {
		display = title
	}
	isRoot := rel == "" && folderPathID == 0
	if isRoot && title == "" {
		display = lib.Name
	}
	if tags == nil {
		tags = []string{}
	}
	writeJSON(w, 200, map[string]any{
		"id": id, "name": display, "folder_name": name, "title": title, "year": nullInt(year), "location": location, "tags": tags,
		"description": desc, "count": total, "direct_count": direct, "cover_id": nullInt(cover), "is_root": isRoot,
		"has_info":    title != "" || location != "" || len(tags) > 0 || desc != "" || year.Valid,
		"library":     map[string]any{"id": lib.ID, "slug": lib.Slug, "name": lib.Name, "kind": lib.Kind},
		"breadcrumbs": crumbs, "children": children,
	})
}

func (a *App) handleShuffleCover(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r, "id")
	var libID int
	if err := a.db.QueryRow(`SELECT library_id FROM folders WHERE id=$1`, id).Scan(&libID); err != nil {
		jsonErr(w, 404, "folder not found")
		return
	}
	if l := a.libByID(libID); l == nil || !canSee(u, l) {
		jsonErr(w, 404, "folder not found")
		return
	}
	var cover sql.NullInt64
	a.db.QueryRow(`WITH RECURSIVE sub AS (SELECT id FROM folders WHERE id=$1 UNION ALL SELECT f.id FROM folders f JOIN sub ON f.parent_id=sub.id)
		SELECT m.id FROM media m WHERE m.folder_id IN (SELECT id FROM sub) AND m.thumb_state=1
		ORDER BY (m.kind='photo') DESC, random() LIMIT 1`, id).Scan(&cover)
	if cover.Valid {
		a.db.Exec(`UPDATE folders SET cover_media_id=$2 WHERE id=$1`, id, cover.Int64)
	}
	writeJSON(w, 200, map[string]any{"cover_id": nullInt(cover)})
}

// ---------- items ----------

type itemScope struct {
	where    []string
	args     []any
	playlist bool
	err      int
}

func (s *itemScope) add(cond string, v ...any) {
	for _, x := range v {
		s.args = append(s.args, x)
		cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(s.args)), 1)
	}
	s.where = append(s.where, cond)
}

func (a *App) buildScope(r *http.Request, u *User) *itemScope {
	q := r.URL.Query()
	s := &itemScope{}
	s.args = []any{u.Name} // $1 is always the user (favorites join)
	s.add("m.library_id = ANY(?)", pq.Array(a.allowedLibIDs(u)))
	s.add("m.thumb_state <> 2") // damaged/unreadable files are hidden
	switch {
	case q.Get("folder") != "":
		fid, _ := strconv.ParseInt(q.Get("folder"), 10, 64)
		s.add("m.folder_id = ?", fid)
	case q.Get("library") != "":
		lid, _ := strconv.Atoi(q.Get("library"))
		lib := a.libByID(lid)
		if lib == nil || !canSee(u, lib) {
			s.err = 404
			return s
		}
		s.add("m.library_id = ?", lid)
		switch lib.Kind {
		case "videos":
			s.add("m.kind = 'video'")
		case "photos":
			s.add("m.kind = 'photo'")
		}
	case q.Get("favorites") != "":
		s.add("f.media_id IS NOT NULL")
	case q.Get("playlist") != "":
		pid, _ := strconv.ParseInt(q.Get("playlist"), 10, 64)
		s.add("m.id IN (SELECT media_id FROM playlist_items WHERE playlist_id = ?)", pid)
		s.playlist = true
	default:
		s.err = 400
	}
	return s
}

func filterCond(f string) string {
	switch f {
	case "photo":
		return "m.kind = 'photo'"
	case "video":
		return "m.kind = 'video'"
	case "4K", "FHD", "HD", "SD":
		return "m.kind = 'video' AND m.quality = '" + f + "'"
	}
	return ""
}

const itemFrom = ` FROM media m LEFT JOIN favorites f ON f.media_id = m.id AND f.user_name = $1 `

func (a *App) handleItems(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	s := a.buildScope(r, u)
	if s.err != 0 {
		jsonErr(w, s.err, "bad scope")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(q.Get("size"))
	if size < 1 || size > 1000 {
		size = 100
	}
	baseWhere := strings.Join(s.where, " AND ")

	// Counts per filter for the chips.
	counts := map[string]int{"all": 0, "photo": 0, "video": 0, "4K": 0, "FHD": 0, "HD": 0, "SD": 0}
	rows, err := a.db.Query(`SELECT m.kind, m.quality, count(*)`+itemFrom+`WHERE `+baseWhere+` GROUP BY m.kind, m.quality`, s.args...)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	for rows.Next() {
		var k, ql string
		var n int
		rows.Scan(&k, &ql, &n)
		counts["all"] += n
		counts[k] += n
		if k == "video" && ql != "" {
			counts[ql] += n
		}
	}
	rows.Close()

	where := baseWhere
	if fc := filterCond(q.Get("filter")); fc != "" {
		where += " AND " + fc
	}
	total := counts["all"]
	if f := q.Get("filter"); f != "" && f != "all" {
		total = counts[f]
	}
	// Video length bands (with the current filter): under 1 min, 1–3, 3–5 and over 5 minutes.
	// "len" shows only one band.
	bands := map[string]string{
		"lt1": "m.duration < 60",
		"1-3": "m.duration >= 60 AND m.duration < 180",
		"3-5": "m.duration >= 180 AND m.duration < 300",
		"gt5": "m.duration >= 300",
	}
	var b1, b3, b5, bl int
	if err := a.db.QueryRow(`SELECT count(*) FILTER (WHERE `+bands["lt1"]+`), count(*) FILTER (WHERE `+bands["1-3"]+`),
		count(*) FILTER (WHERE `+bands["3-5"]+`), count(*) FILTER (WHERE `+bands["gt5"]+`)`+itemFrom+`WHERE `+where+` AND m.kind = 'video' AND m.duration > 0`,
		s.args...).Scan(&b1, &b3, &b5, &bl); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	durCounts := map[string]int{"lt1": b1, "1-3": b3, "3-5": b5, "gt5": bl}
	if band, ok := bands[q.Get("len")]; ok {
		where += " AND m.kind = 'video' AND m.duration > 0 AND " + band
		total = durCounts[q.Get("len")]
	}
	order := "m.sort_name ASC, m.id ASC"
	switch q.Get("sort") {
	case "desc":
		order = "m.sort_name DESC, m.id DESC"
	case "dur": // longest first; photos last
		order = "m.duration DESC, m.sort_name ASC, m.id ASC"
	case "dur_asc":
		order = "(m.duration = 0) ASC, m.duration ASC, m.sort_name ASC, m.id ASC"
	}
	from := itemFrom
	if s.playlist {
		pid, _ := strconv.ParseInt(q.Get("playlist"), 10, 64)
		s.args = append(s.args, pid)
		from += fmt.Sprintf(" JOIN playlist_items pi ON pi.media_id = m.id AND pi.playlist_id = $%d ", len(s.args))
		order = "pi.position ASC"
	}
	args := append(append([]any{}, s.args...), size, (page-1)*size)
	query := `SELECT m.id, m.folder_id, m.library_id, m.name, m.kind, m.quality, m.duration, m.width, m.height, m.mtime, m.thumb_state, f.media_id IS NOT NULL` +
		from + `WHERE ` + where + ` ORDER BY ` + order + fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err = a.db.Query(query, args...)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, folderID, mtime int64
		var libID, width, height, thumb int
		var name, kind, quality string
		var dur float64
		var fav bool
		rows.Scan(&id, &folderID, &libID, &name, &kind, &quality, &dur, &width, &height, &mtime, &thumb, &fav)
		items = append(items, map[string]any{"id": id, "folder_id": folderID, "name": name, "kind": kind, "quality": quality,
			"duration": dur, "width": width, "height": height, "v": mtime, "thumb": thumb == 1, "fav": fav})
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "page": page, "size": size, "counts": counts, "dur_counts": durCounts})
}

// handleLetters returns, for each letter, the offset of its first item in the
// current scope + filter + sort, so the client can jump to the right page.
func (a *App) handleLetters(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	s := a.buildScope(r, u)
	if s.err != 0 || s.playlist {
		writeJSON(w, 200, []any{})
		return
	}
	q := r.URL.Query()
	where := strings.Join(s.where, " AND ")
	if fc := filterCond(q.Get("filter")); fc != "" {
		where += " AND " + fc
	}
	desc := q.Get("sort") == "desc"
	letters := "abcdefghijklmnopqrstuvwxyz"
	var sel []string
	sel = append(sel, "count(*)", "count(*) FILTER (WHERE m.sort_name < 'a' OR m.sort_name >= '{')")
	for i := 0; i < 26; i++ {
		lo := string(letters[i])
		hi := string(rune(letters[i] + 1))
		sel = append(sel, fmt.Sprintf("count(*) FILTER (WHERE m.sort_name >= '%s' AND m.sort_name < '%s')", lo, hi))
	}
	vals := make([]int64, 28)
	ptrs := make([]any, 28)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := a.db.QueryRow(`SELECT `+strings.Join(sel, ", ")+itemFrom+`WHERE `+where, s.args...).Scan(ptrs...); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	// "#" bucket: names before 'a' (digits etc.). Names after 'z' are rare; they sit at the end.
	var before int64
	db := a.db
	db.QueryRow(`SELECT count(*)`+itemFrom+`WHERE `+where+` AND m.sort_name < 'a'`, s.args...).Scan(&before)
	total := vals[0]
	out := []map[string]any{}
	counts := vals[2:]
	if !desc {
		out = append(out, map[string]any{"letter": "#", "offset": 0, "count": vals[1]})
		off := before
		for i := 0; i < 26; i++ {
			out = append(out, map[string]any{"letter": strings.ToUpper(string(letters[i])), "offset": off, "count": counts[i]})
			off += counts[i]
		}
	} else {
		after := vals[1] - before // names >= '{'
		off := after
		res := make([]map[string]any, 26)
		for i := 25; i >= 0; i-- {
			res[i] = map[string]any{"letter": strings.ToUpper(string(letters[i])), "offset": off, "count": counts[i]}
			off += counts[i]
		}
		out = append(out, map[string]any{"letter": "#", "offset": total - before, "count": vals[1]})
		out = append(out, res...)
	}
	writeJSON(w, 200, out)
}

// ---------- media ----------

type mediaRow struct {
	ID, FolderID         int64
	LibID                int
	PathID               int64
	Rel, Name, Kind      string
	Quality, VCodec      string
	ACodec               string
	Width, Height        int
	Duration             float64
	Size, Mtime, Bitrate int64
}

func (a *App) loadMedia(r *http.Request, id int64) (*mediaRow, *Library, bool) {
	m := &mediaRow{}
	err := a.db.QueryRow(`SELECT id, folder_id, library_id, path_id, rel_path, name, kind, quality, vcodec, acodec, width, height, duration, size, mtime, bitrate
		FROM media WHERE id=$1`, id).Scan(&m.ID, &m.FolderID, &m.LibID, &m.PathID, &m.Rel, &m.Name, &m.Kind, &m.Quality, &m.VCodec, &m.ACodec,
		&m.Width, &m.Height, &m.Duration, &m.Size, &m.Mtime, &m.Bitrate)
	if err != nil {
		return nil, nil, false
	}
	lib := a.libByID(m.LibID)
	if lib == nil || lib.Root(m.PathID) == "" {
		return nil, nil, false
	}
	if a.apiKeyOK(r) {
		return m, lib, true
	}
	u := currentUser(r)
	if u == nil || !canSee(u, lib) {
		return nil, nil, false
	}
	return m, lib, true
}

func (a *App) handleMedia(w http.ResponseWriter, r *http.Request) {
	m, lib, ok := a.loadMedia(r, pathID(r, "id"))
	if !ok {
		jsonErr(w, 404, "not found")
		return
	}
	var fav bool
	a.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM favorites WHERE user_name=$1 AND media_id=$2)`, currentUser(r).Name, m.ID).Scan(&fav)
	var ftitle, fname, floc string
	var fyear sql.NullInt64
	var ftags []string
	a.db.QueryRow(`SELECT name, title, year, location, tags FROM folders WHERE id=$1`, m.FolderID).Scan(&fname, &ftitle, &fyear, &floc, pq.Array(&ftags))
	if ftags == nil {
		ftags = []string{}
	}
	dir := filepath.ToSlash(filepath.Dir(m.Rel))
	if dir == "." {
		dir = ""
	}
	writeJSON(w, 200, map[string]any{
		"id": m.ID, "name": m.Name, "kind": m.Kind, "quality": m.Quality, "width": m.Width, "height": m.Height,
		"duration": m.Duration, "size": m.Size, "vcodec": m.VCodec, "acodec": m.ACodec, "bitrate": m.Bitrate, "v": m.Mtime,
		"folder_id": m.FolderID, "path": "/" + lib.Slug + "/" + dir, "fav": fav,
		"direct_playable": directPlayable(m.Name, m.VCodec),
		"folder":          map[string]any{"name": fname, "title": ftitle, "year": nullInt(fyear), "location": floc, "tags": ftags},
		"library":         map[string]any{"id": lib.ID, "slug": lib.Slug, "name": lib.Name, "kind": lib.Kind},
	})
}

func (a *App) handleThumb(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	m, lib, ok := a.loadMedia(r, id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p := findThumb(a.cfg.DataDir, id)
	if p == "" {
		p = thumbPath(a.cfg.DataDir, id)
		// Thumbnail file missing (e.g. data folder cleared): rebuild it now.
		select {
		case a.thumbSlots <- struct{}{}:
			abs := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
			var gerr error
			if m.Kind == "video" {
				gerr = makeVideoThumb(r.Context(), a.cfg.FFmpeg, abs, p, m.Duration)
			} else {
				gerr = makePhotoThumb(r.Context(), a.cfg.FFmpeg, abs, p)
			}
			<-a.thumbSlots
			if gerr != nil {
				a.db.Exec(`UPDATE media SET thumb_state=2 WHERE id=$1`, id)
				http.NotFound(w, r)
				return
			}
			a.db.Exec(`UPDATE media SET thumb_state=1 WHERE id=$1`, id)
			if q := findThumb(a.cfg.DataDir, id); q != "" {
				p = q
			}
		case <-time.After(15 * time.Second):
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	http.ServeFile(w, r, p)
}

func (a *App) handleOriginal(w http.ResponseWriter, r *http.Request) {
	m, lib, ok := a.loadMedia(r, pathID(r, "id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	abs := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
	f, err := os.Open(abs)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("download") != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", m.Name))
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, m.Name, st.ModTime(), f)
}

func (a *App) handleStream(w http.ResponseWriter, r *http.Request) {
	m, lib, ok := a.loadMedia(r, pathID(r, "id"))
	if !ok || m.Kind != "video" {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query().Get("q")
	p, isPreset := presets[q]
	if !isPreset {
		a.handleOriginal(w, r)
		return
	}
	start, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
	abs := filepath.Join(lib.Root(m.PathID), filepath.FromSlash(m.Rel))
	a.streamTranscode(w, r, abs, start, p)
}

// ---------- favorites ----------

func (a *App) handleFavorites(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var body struct {
		IDs []int64 `json:"ids"`
		On  bool    `json:"on"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	var err error
	if body.On {
		_, err = a.db.Exec(`INSERT INTO favorites (user_name, media_id)
			SELECT $1, m.id FROM media m WHERE m.id = ANY($2) AND m.library_id = ANY($3) ON CONFLICT DO NOTHING`,
			u.Name, pq.Array(body.IDs), pq.Array(a.allowedLibIDs(u)))
	} else {
		_, err = a.db.Exec(`DELETE FROM favorites WHERE user_name=$1 AND media_id = ANY($2)`, u.Name, pq.Array(body.IDs))
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- playlists (global) ----------

func (a *App) handlePlaylists(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	rows, err := a.db.Query(`SELECT p.id, p.name, p.created_by,
		(SELECT count(*) FROM playlist_items pi JOIN media m ON m.id=pi.media_id WHERE pi.playlist_id=p.id AND m.library_id = ANY($1)),
		(SELECT pi.media_id FROM playlist_items pi JOIN media m ON m.id=pi.media_id WHERE pi.playlist_id=p.id AND m.library_id = ANY($1) AND m.thumb_state=1 ORDER BY pi.position LIMIT 1)
		FROM playlists p ORDER BY lower(p.name)`, pq.Array(a.allowedLibIDs(u)))
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var name, by string
		var count int
		var cover sql.NullInt64
		rows.Scan(&id, &name, &by, &count, &cover)
		out = append(out, map[string]any{"id": id, "name": name, "created_by": by, "count": count, "cover_id": nullInt(cover)})
	}
	writeJSON(w, 200, out)
}

func (a *App) handlePlaylistCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string  `json:"name"`
		IDs  []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		jsonErr(w, 400, "name required")
		return
	}
	var id int64
	if err := a.db.QueryRow(`INSERT INTO playlists (name, created_by) VALUES ($1,$2) RETURNING id`, strings.TrimSpace(body.Name), currentUser(r).Name).Scan(&id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if len(body.IDs) > 0 {
		a.addToPlaylist(id, body.IDs)
	}
	writeJSON(w, 200, map[string]any{"id": id})
}

func (a *App) addToPlaylist(pid int64, ids []int64) error {
	_, err := a.db.Exec(`INSERT INTO playlist_items (playlist_id, media_id, position)
		SELECT $1, x.id, COALESCE((SELECT max(position) FROM playlist_items WHERE playlist_id=$1),0) + x.ord
		FROM unnest($2::bigint[]) WITH ORDINALITY AS x(id, ord)
		WHERE EXISTS (SELECT 1 FROM media WHERE id = x.id)
		ON CONFLICT DO NOTHING`, pid, pq.Array(ids))
	return err
}

func (a *App) handlePlaylistGet(w http.ResponseWriter, r *http.Request) {
	var name, by string
	if err := a.db.QueryRow(`SELECT name, created_by FROM playlists WHERE id=$1`, pathID(r, "id")).Scan(&name, &by); err != nil {
		jsonErr(w, 404, "not found")
		return
	}
	writeJSON(w, 200, map[string]any{"id": pathID(r, "id"), "name": name, "created_by": by})
}

func (a *App) handlePlaylistUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		jsonErr(w, 400, "name required")
		return
	}
	a.db.Exec(`UPDATE playlists SET name=$2 WHERE id=$1`, pathID(r, "id"), strings.TrimSpace(body.Name))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handlePlaylistDelete(w http.ResponseWriter, r *http.Request) {
	a.db.Exec(`DELETE FROM playlists WHERE id=$1`, pathID(r, "id"))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handlePlaylistItems(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Remove bool    `json:"remove"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	pid := pathID(r, "id")
	var err error
	if body.Remove {
		_, err = a.db.Exec(`DELETE FROM playlist_items WHERE playlist_id=$1 AND media_id = ANY($2)`, pid, pq.Array(body.IDs))
	} else {
		err = a.addToPlaylist(pid, body.IDs)
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- scan ----------

func (a *App) handleScanStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.scanner.Status())
}

func (a *App) handleScanStart(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "all" {
		for _, l := range a.libs.All() {
			if l.Enabled {
				a.scanner.Enqueue(l.Slug)
			}
		}
	} else if err := a.scanner.Enqueue(slug); err != nil {
		jsonErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 202, a.scanner.Status())
}

func (a *App) handleScanCancel(w http.ResponseWriter, r *http.Request) {
	a.scanner.Cancel()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := contextTimeout(r, 3*time.Second)
	defer cancel()
	if err := a.db.PingContext(ctx); err != nil {
		writeJSON(w, 503, map[string]string{"status": "db down", "error": err.Error(), "version": version})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok", "version": version, "rev": assetRevision})
}

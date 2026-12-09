// collections.go: collections, the shared lists of albums.

package main

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/lib/pq"
)

// Collections are global lists of albums (folders), like playlists are lists of items.

func (a *App) handleCollections(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	rows, err := a.db.Query(`SELECT c.id, c.name, c.created_by,
		(SELECT count(*) FROM collection_items ci JOIN folders f ON f.id=ci.folder_id WHERE ci.collection_id=c.id AND f.library_id = ANY($1) AND f.total_count > 0),
		(SELECT f.cover_media_id FROM collection_items ci JOIN folders f ON f.id=ci.folder_id WHERE ci.collection_id=c.id AND f.library_id = ANY($1) AND f.cover_media_id IS NOT NULL ORDER BY ci.position LIMIT 1)
		FROM collections c ORDER BY lower(c.name)`, pq.Array(a.allowedLibIDs(u)))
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

func (a *App) addToCollection(cid int64, ids []int64) error {
	_, err := a.db.Exec(`INSERT INTO collection_items (collection_id, folder_id, position)
		SELECT $1, x.id, COALESCE((SELECT max(position) FROM collection_items WHERE collection_id=$1),0) + x.ord
		FROM unnest($2::bigint[]) WITH ORDINALITY AS x(id, ord)
		WHERE EXISTS (SELECT 1 FROM folders WHERE id = x.id)
		ON CONFLICT DO NOTHING`, cid, pq.Array(ids))
	return err
}

func (a *App) handleCollectionCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string  `json:"name"`
		IDs  []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		jsonErr(w, 400, "name required")
		return
	}
	var id int64
	if err := a.db.QueryRow(`INSERT INTO collections (name, created_by) VALUES ($1,$2) RETURNING id`, strings.TrimSpace(body.Name), currentUser(r).Name).Scan(&id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if len(body.IDs) > 0 {
		a.addToCollection(id, body.IDs)
	}
	writeJSON(w, 200, map[string]any{"id": id})
}

func (a *App) handleCollectionGet(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := pathID(r, "id")
	var name, by string
	if err := a.db.QueryRow(`SELECT name, created_by FROM collections WHERE id=$1`, id).Scan(&name, &by); err != nil {
		jsonErr(w, 404, "not found")
		return
	}
	rows, err := a.db.Query(`SELECT f.id, f.name, f.title, f.year, f.total_count, f.cover_media_id, f.total_photos, f.total_videos, f.library_id, f.rel_path, f.path_id
		FROM collection_items ci JOIN folders f ON f.id = ci.folder_id
		WHERE ci.collection_id=$1 AND f.library_id = ANY($2) AND f.total_count > 0 ORDER BY ci.position`, id, pq.Array(a.allowedLibIDs(u)))
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	albums := []map[string]any{}
	for rows.Next() {
		var fid, pid int64
		var fn, ft, rel string
		var fy, cover sql.NullInt64
		var cnt, ph, vi, lid int
		rows.Scan(&fid, &fn, &ft, &fy, &cnt, &cover, &ph, &vi, &lid, &rel, &pid)
		display := fn
		if ft != "" {
			display = ft
		}
		libName := ""
		if l := a.libByID(lid); l != nil {
			libName = l.Name
			if rel == "" && pid == 0 && ft == "" {
				display = l.Name
			}
		}
		albums = append(albums, map[string]any{"id": fid, "name": display, "year": nullInt(fy), "count": cnt, "photos": ph, "videos": vi,
			"cover_id": nullInt(cover), "library": libName})
	}
	writeJSON(w, 200, map[string]any{"id": id, "name": name, "created_by": by, "albums": albums})
}

func (a *App) handleCollectionUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		jsonErr(w, 400, "name required")
		return
	}
	a.db.Exec(`UPDATE collections SET name=$2 WHERE id=$1`, pathID(r, "id"), strings.TrimSpace(body.Name))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleCollectionDelete(w http.ResponseWriter, r *http.Request) {
	a.db.Exec(`DELETE FROM collections WHERE id=$1`, pathID(r, "id"))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleCollectionFolders(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int64 `json:"ids"`
		Remove bool    `json:"remove"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		jsonErr(w, 400, "ids required")
		return
	}
	cid := pathID(r, "id")
	var err error
	if body.Remove {
		_, err = a.db.Exec(`DELETE FROM collection_items WHERE collection_id=$1 AND folder_id = ANY($2)`, cid, pq.Array(body.IDs))
	} else {
		err = a.addToCollection(cid, body.IDs)
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

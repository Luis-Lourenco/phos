// plug_external.go: your own plugins, found in PLUGINS_DIR (default /plugins).
//
// Each plugin is a folder with a plugin.json:
//
//	{ "id": "strip-prefixes", "name": "Strip camera prefixes", "version": "1.0",
//	  "description": "IMG_1234.jpg → 1234.jpg",
//	  "run": ["python3", "plugin.py"],
//	  "params": [ { "key": "prefixes", "label": "Prefixes", "type": "text", "default": "IMG_, DSC_" } ] }
//
// Phos runs the program in the plugin folder, writes a JSON request to its stdin
// and reads proposed actions from its stdout:
//
//	stdin:  { "params": {...}, "library": {...}, "album": "...", "files": [ {id, name, path, rel, album, kind, size, ...} ] }
//	stdout: { "actions": [ { "kind": "rename", "id": 12, "name": "new.jpg" },
//	                       { "kind": "trash",  "id": 34, "reason": "blurry" } ] }
//
// A plugin only proposes; Phos shows the preview and applies, with undo. Allowed kinds:
// rename (same folder, same media type) and trash (to the Bin). Anything else is ignored.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type extManifest struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description string        `json:"description"`
	Run         []string      `json:"run"`
	Params      []PluginParam `json:"params"`
	TimeoutMin  int           `json:"timeout_minutes"`
}

type extPlugin struct {
	dir string
	m   extManifest
}

var pluginIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,48}$`)

func (r *TaskRunner) loadExternal() {
	dir := r.a.cfg.PluginsDir
	r.mu.Lock()
	for id, p := range r.plugins {
		if _, ok := p.(*extPlugin); ok {
			delete(r.plugins, id)
		}
	}
	r.extErrs = nil
	r.mu.Unlock()
	if dir == "" {
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return // no plugins folder: fine
	}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		pdir := filepath.Join(dir, e.Name())
		info := PluginInfo{ID: e.Name(), Name: e.Name(), Source: "external"}
		b, err := os.ReadFile(filepath.Join(pdir, "plugin.json"))
		if err != nil {
			continue // not a plugin folder
		}
		var m extManifest
		if err := json.Unmarshal(b, &m); err != nil {
			info.Error = "plugin.json: " + err.Error()
		} else if !pluginIDRe.MatchString(m.ID) {
			info.Error = "plugin.json: id must be 2–49 lower-case letters, digits, dot, dash or underscore"
		} else if len(m.Run) == 0 {
			info.Error = "plugin.json: \"run\" is empty"
		}
		r.mu.Lock()
		if info.Error == "" {
			if _, dup := r.plugins[m.ID]; dup {
				info.Error = "another plugin already uses the id " + m.ID
			}
		}
		if info.Error != "" {
			r.extErrs = append(r.extErrs, info)
		} else {
			r.plugins[m.ID] = &extPlugin{dir: pdir, m: m}
		}
		r.mu.Unlock()
		if info.Error != "" {
			log.Printf("plugin %s: %s", e.Name(), info.Error)
		}
	}
}

func (p *extPlugin) Info() PluginInfo {
	return PluginInfo{ID: p.m.ID, Name: p.m.Name, Description: p.m.Description, Version: p.m.Version, Source: "external", Params: p.m.Params}
}

func (p *extPlugin) Plan(ctx context.Context, pc *PlanCtx) ([]*Action, error) {
	media, err := pc.Media(ctx)
	if err != nil {
		return nil, err
	}
	folders, _ := pc.Folders(ctx)
	album := map[int64]string{}
	for _, f := range folders {
		album[f.ID] = f.Rel
	}
	type file struct {
		ID       int64   `json:"id"`
		Name     string  `json:"name"`
		Path     string  `json:"path"`
		Rel      string  `json:"rel"`
		Album    string  `json:"album"`
		Kind     string  `json:"kind"`
		Size     int64   `json:"size"`
		Mtime    int64   `json:"mtime"`
		Width    int     `json:"width,omitempty"`
		Height   int     `json:"height,omitempty"`
		Duration float64 `json:"duration,omitempty"`
		VCodec   string  `json:"vcodec,omitempty"`
	}
	byID := map[int64]scopeMedia{}
	files := make([]file, 0, len(media))
	for _, m := range media {
		byID[m.ID] = m
		files = append(files, file{m.ID, m.Name, m.Abs, m.Rel, album[m.FolderID], m.Kind, m.Size, m.Mtime, m.Width, m.Height, m.Duration, m.VCodec})
	}
	scope := ""
	if pc.Folder != nil {
		scope = pc.Folder.rel
	}
	req, _ := json.Marshal(map[string]any{"params": pc.Params, "library": map[string]any{"id": pc.Lib.ID, "name": pc.Lib.Name, "kind": pc.Lib.Kind},
		"album": scope, "files": files})
	timeout := time.Duration(p.m.TimeoutMin) * time.Minute
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, p.m.Run[0], p.m.Run[1:]...)
	cmd.Dir = p.dir
	cmd.Stdin = bytes.NewReader(req)
	cmd.Env = append(os.Environ(), "PHOS_PLUGIN_DIR="+p.dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	pc.Progress(0, len(media))
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return nil, fmt.Errorf("plugin failed: %v %s", err, msg)
	}
	var resp struct {
		Actions []struct {
			Kind   string `json:"kind"`
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("plugin output is not valid JSON: %v", err)
	}
	var acts []*Action
	seen := map[int64]bool{}
	taken := map[int64]map[string]bool{} // folder → names
	for _, m := range media {
		if taken[m.FolderID] == nil {
			taken[m.FolderID] = map[string]bool{}
		}
		taken[m.FolderID][strings.ToLower(m.Name)] = true
	}
	for _, a := range resp.Actions {
		m, ok := byID[a.ID]
		if !ok || seen[a.ID] {
			continue
		}
		switch a.Kind {
		case "rename":
			n := strings.TrimSpace(a.Name)
			if !validFileName(n) || mediaKind(n) != m.Kind || n == m.Name {
				continue
			}
			if taken[m.FolderID][strings.ToLower(n)] && !strings.EqualFold(n, m.Name) {
				n = uniqueIn(taken[m.FolderID], strings.TrimSuffix(n, path.Ext(n)), path.Ext(n))
			} else {
				taken[m.FolderID][strings.ToLower(n)] = true
			}
			seen[a.ID] = true
			acts = append(acts, &Action{Kind: actRenameMedia, MediaID: m.ID, Before: m.Rel, After: path.Join(path.Dir(m.Rel), n),
				Params: map[string]any{"name": n}, SizeBefore: m.Size, SizeAfter: m.Size})
		case "trash":
			seen[a.ID] = true
			after := "→ Bin"
			if r := strings.TrimSpace(a.Reason); r != "" {
				after += " · " + r
			}
			acts = append(acts, &Action{Kind: actTrashMedia, MediaID: m.ID, Before: m.Rel, After: after,
				Params: map[string]any{"reason": a.Reason}, SizeBefore: m.Size, SizeAfter: 0})
		}
	}
	pc.Progress(len(media), len(media))
	return acts, nil
}

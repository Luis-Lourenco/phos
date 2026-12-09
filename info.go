// info.go: the optional per-folder .info file (title, year, location, tags, cover, skip rules).

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// FolderInfo is the content of an optional ".info" file in a folder.
// The format is a small subset of YAML:
//
//	title: Algarve Summer
//	year: 2019
//	location: Lagos, Portugal
//	tags: [beach, family, holiday]   (or a "- item" list on the next lines)
//	cover: IMG_20190714_1832.jpg
//	description: Two weeks in the south.
//	skip: true                       (ignore this folder and everything below it)
//	skip_dirs: [Raw, Edits]          (ignore these sub-folders; alias: skip_albums)
type FolderInfo struct {
	Skip        bool
	SkipDirs    []string
	Title       string
	Year        int
	Location    string
	Tags        []string
	Cover       string
	Description string
}

func readFolderInfo(path string) (*FolderInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info := &FolderInfo{Tags: []string{}}
	sc := bufio.NewScanner(f)
	var listKey string
	for sc.Scan() {
		raw := strings.TrimRight(sc.Text(), "\r ")
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "- ") && listKey != "" {
			v := unquote(strings.TrimSpace(line[2:]))
			if listKey == "tags" {
				info.Tags = append(info.Tags, v)
			} else if listKey == "skip_dirs" {
				info.SkipDirs = append(info.SkipDirs, v)
			}
			continue
		}
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		listKey = ""
		switch key {
		case "title":
			info.Title = unquote(val)
		case "year":
			info.Year, _ = strconv.Atoi(unquote(val))
		case "location":
			info.Location = unquote(val)
		case "cover":
			info.Cover = unquote(val)
		case "description":
			info.Description = unquote(val)
		case "skip", "hidden", "ignore":
			v := strings.ToLower(unquote(val))
			info.Skip = v == "true" || v == "yes" || v == "1"
		case "tags", "skip_dirs", "skip_albums", "skip_folders":
			k := "tags"
			if key != "tags" {
				k = "skip_dirs"
			}
			if val == "" {
				listKey = k
				continue
			}
			for _, t := range parseInlineList(val) {
				if k == "tags" {
					info.Tags = append(info.Tags, t)
				} else {
					info.SkipDirs = append(info.SkipDirs, t)
				}
			}
		}
	}
	return info, sc.Err()
}

func parseInlineList(val string) []string {
	val = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(val), "]"), "[")
	var out []string
	for _, t := range strings.Split(val, ",") {
		t = unquote(strings.TrimSpace(t))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// skipSet returns the sub-folder names listed in skip_dirs (case-insensitive).
func (fi *FolderInfo) skipSet() map[string]bool {
	m := map[string]bool{}
	for _, d := range fi.SkipDirs {
		m[strings.ToLower(strings.Trim(d, "/"))] = true
	}
	return m
}

func unquote(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

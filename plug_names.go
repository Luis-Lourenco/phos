// plug_names.go: the "Name cleaner" tool, modelled on the normalizer's copy step.
//
//   - Album names in plain ASCII (Férias → Ferias), Cyrillic written in Latin letters
//     (Отпуск → Otpusk, Київ → Kyiv), version and copy words removed, clashes numbered -1, -2.
//   - Optionally merges sub-albums into their top album (flatten).
//   - File names: keep, ph-/vi-<8 hex> from the file contents, or the date taken.
//   - Extensions in lower case (.JPG → .jpg, .jpeg → .jpg).

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type nameCleaner struct{}

func (nameCleaner) Info() PluginInfo {
	return PluginInfo{
		ID: "name-cleaner", Name: "Name cleaner", Version: "1.0", Source: "builtin",
		Description: "Cleans album names, can merge sub-albums into their album, and renames files by a hash or by the date taken.",
		Params: []PluginParam{
			{Key: "albums", Label: "Clean album names", Type: "bool", Default: true,
				Help: "Plain ASCII, versions (V1, v1.5) and copy words removed, clashes numbered -1, -2."},
			{Key: "album_depth", Label: "Which albums", Type: "select", Default: "top", Options: []string{"top", "all"}},
			{Key: "translit", Label: "Write Cyrillic in Latin letters", Type: "bool", Default: true, Help: "Отпуск → Otpusk, Київ → Kyiv. Not a translation."},
			{Key: "remove_words", Label: "Also remove these words", Type: "text", Default: "", Help: "Comma separated, e.g. final, edit"},
			{Key: "flatten", Label: "Merge sub-albums into their album", Type: "bool", Default: false,
				Help: "Files from every sub-album move up into the top album (or into the chosen album). Empty folders are removed."},
			{Key: "file_names", Label: "File names", Type: "select", Default: "keep", Options: []string{"keep", "hash", "date"},
				Help: "hash: ph-1a2b3c4d.jpg / vi-…mp4 from the file contents. date: 2019-07-14_18-32-05.jpg from the date taken."},
			{Key: "lower_ext", Label: "Lower-case extensions", Type: "bool", Default: true, Help: ".JPG → .jpg, .jpeg → .jpg"},
		},
	}
}

// ----- album names -----

var latinFold = map[rune]string{
	'á': "a", 'à': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'Á': "A", 'À': "A", 'Â': "A", 'Ã': "A", 'Ä': "A", 'Å': "A", 'Ā': "A", 'Ă': "A", 'Ą': "A",
	'ç': "c", 'ć': "c", 'č': "c", 'Ç': "C", 'Ć': "C", 'Č': "C", 'ď': "d", 'đ': "d", 'Ď': "D", 'Đ': "D",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ę': "e", 'ě': "e", 'É': "E", 'È': "E", 'Ê': "E", 'Ë': "E", 'Ē': "E", 'Ę': "E", 'Ě': "E",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i", 'Í': "I", 'Ì': "I", 'Î': "I", 'Ï': "I", 'Ī': "I",
	'ñ': "n", 'ń': "n", 'ň': "n", 'Ñ': "N", 'Ń': "N", 'Ň': "N",
	'ó': "o", 'ò': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ő': "o", 'Ó': "O", 'Ò': "O", 'Ô': "O", 'Õ': "O", 'Ö': "O", 'Ø': "O", 'Ō': "O", 'Ő': "O",
	'ú': "u", 'ù': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u", 'ű': "u", 'Ú': "U", 'Ù': "U", 'Û': "U", 'Ü': "U", 'Ū': "U", 'Ů': "U", 'Ű': "U",
	'ý': "y", 'ÿ': "y", 'Ý': "Y", 'ł': "l", 'Ł': "L", 'ř': "r", 'Ř': "R", 'ś': "s", 'š': "s", 'ș': "s", 'ş': "s", 'Ś': "S", 'Š': "S", 'Ș': "S", 'Ş': "S",
	'ť': "t", 'ț': "t", 'Ť': "T", 'Ț': "T", 'ź': "z", 'ż': "z", 'ž': "z", 'Ź': "Z", 'Ż': "Z", 'Ž': "Z",
	'ß': "ss", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE", 'ð': "d", 'Ð': "D", 'þ': "th", 'Þ': "Th",
	'–': "-", '—': "-", '‘': "'", '’': "'", '“': "", '”': "", '«': "", '»': "", '…': "...", 'º': "o", 'ª': "a",
}

// Russian (default) and Ukrainian (when і ї є ґ appear) romanisation.
var cyrRU = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f",
	'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}
var cyrUAOverride = map[rune]string{'г': "h", 'ґ': "g", 'е': "e", 'є': "ye", 'и': "y", 'і': "i", 'ї': "i", 'й': "i", 'х': "kh", 'щ': "shch", '\'': "", '’': ""}

func translit(s string) string {
	ua := strings.ContainsAny(strings.ToLower(s), "іїєґ")
	var b strings.Builder
	for _, r := range s {
		lr := unicode.ToLower(r)
		var t string
		ok := false
		if ua {
			t, ok = cyrUAOverride[lr]
		}
		if !ok {
			t, ok = cyrRU[lr]
		}
		if !ok {
			b.WriteRune(r)
			continue
		}
		if r != lr && t != "" { // upper case: capitalise the first letter
			t = strings.ToUpper(t[:1]) + t[1:]
		}
		b.WriteString(t)
	}
	return b.String()
}

var (
	reVersion = regexp.MustCompile(`(?i)(^|[\s_\-.(\[])v[\s_]?\d+(\.\d+)*([\s_\-.)\]]|$)`)
	reSpaces  = regexp.MustCompile(`[\s_]{2,}|\s+`)
	reDashes  = regexp.MustCompile(`-{2,}`)
	reEmpty   = regexp.MustCompile(`\(\s*\)|\[\s*\]`)
	// Words that only mark a copy, e.g. "Férias - Cópia", "Nova pasta (2)".
	defaultRemove = []string{"copy of", "cópia de", "copia de", "nova pasta", "new folder", "copy", "cópia", "copia"}
)

func cleanAlbumName(name string, doTranslit bool, extra []string) string {
	s := name
	if doTranslit {
		s = translit(s)
	}
	// remove copy words (whole words, any case) before folding so "cópia" matches
	words := append(append([]string{}, extra...), defaultRemove...)
	sort.Slice(words, func(i, j int) bool { return len(words[i]) > len(words[j]) })
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)(^|[\s_\-.(\[])` + regexp.QuoteMeta(w) + `([\s_\-.)\]]|$)`)
		for i := 0; i < 3; i++ {
			s = re.ReplaceAllString(s, "$1$2")
		}
	}
	for i := 0; i < 3; i++ {
		s = reVersion.ReplaceAllString(s, "$1$3")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 128:
			if r >= 32 && !strings.ContainsRune(`<>:"/\|?*`, r) {
				b.WriteRune(r)
			}
		default:
			if f, ok := latinFold[r]; ok {
				b.WriteString(f)
			}
		}
	}
	s = reEmpty.ReplaceAllString(b.String(), "")
	s = reSpaces.ReplaceAllString(s, " ")
	s = reDashes.ReplaceAllString(s, "-")
	s = strings.Trim(s, " -_.,")
	return s
}

// ----- file names -----

// sampleHash: sha256 of the size, the first and the last MiB. Same idea as hashing the
// whole file, without reading 20 GB videos end to end.
func sampleHash(p string, size int64) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	fmt.Fprintf(h, "%d|", size)
	const chunk = 1 << 20
	if _, err := io.CopyN(h, f, chunk); err != nil && err != io.EOF {
		return "", err
	}
	if size > 2*chunk {
		if _, err := f.Seek(-chunk, io.SeekEnd); err != nil {
			return "", err
		}
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:8], nil
}

// photoTaken reads DateTimeOriginal (or DateTime) from a JPEG's EXIF.
func photoTaken(p string) (time.Time, bool) {
	f, err := os.Open(p)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	head := make([]byte, 128*1024)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if len(head) < 4 || head[0] != 0xFF || head[1] != 0xD8 {
		return time.Time{}, false
	}
	for i := 2; i+4 < len(head); {
		if head[i] != 0xFF {
			break
		}
		marker := head[i+1]
		seg := int(head[i+2])<<8 | int(head[i+3])
		if marker == 0xE1 && i+4+seg <= len(head) && string(head[i+4:i+10]) == "Exif\x00\x00" {
			return tiffDate(head[i+10 : i+2+seg])
		}
		if marker == 0xDA {
			break
		}
		i += 2 + seg
	}
	return time.Time{}, false
}

func tiffDate(t []byte) (time.Time, bool) {
	if len(t) < 8 {
		return time.Time{}, false
	}
	le := t[0] == 'I'
	u16 := func(o int) int {
		if o+2 > len(t) {
			return 0
		}
		if le {
			return int(t[o]) | int(t[o+1])<<8
		}
		return int(t[o])<<8 | int(t[o+1])
	}
	u32 := func(o int) int {
		if o+4 > len(t) {
			return 0
		}
		if le {
			return int(t[o]) | int(t[o+1])<<8 | int(t[o+2])<<16 | int(t[o+3])<<24
		}
		return int(t[o])<<24 | int(t[o+1])<<16 | int(t[o+2])<<8 | int(t[o+3])
	}
	str := func(off, n int) string {
		if off < 0 || off+n > len(t) {
			return ""
		}
		return strings.TrimRight(string(t[off:off+n]), "\x00 ")
	}
	var dateTime, original string
	var exifIFD int
	readIFD := func(off int, top bool) {
		if off <= 0 || off+2 > len(t) {
			return
		}
		n := u16(off)
		for k := 0; k < n && k < 400; k++ {
			e := off + 2 + k*12
			tag, cnt := u16(e), u32(e+4)
			switch {
			case top && tag == 0x8769:
				exifIFD = u32(e + 8)
			case top && tag == 0x0132 && cnt >= 19:
				dateTime = str(u32(e+8), 19)
			case !top && (tag == 0x9003 || tag == 0x9004) && cnt >= 19 && original == "":
				original = str(u32(e+8), 19)
			}
		}
	}
	readIFD(u32(4), true)
	readIFD(exifIFD, false)
	for _, s := range []string{original, dateTime} {
		if tm, err := time.ParseInLocation("2006:01:02 15:04:05", s, time.Local); err == nil && tm.Year() > 1900 {
			return tm, true
		}
	}
	return time.Time{}, false
}

// videoTaken reads creation_time from the container (ffprobe), shown in local time.
func videoTaken(ctx context.Context, ffprobe, p string) (time.Time, bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-show_entries", "format_tags=creation_time",
		"-of", "default=nw=1:nk=1", p).Output()
	if err != nil {
		return time.Time{}, false
	}
	s := strings.TrimSpace(string(out))
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if tm, err := time.Parse(layout, s); err == nil && tm.Year() > 1971 {
			return tm.Local(), true
		}
	}
	return time.Time{}, false
}

func normExt(name string, lower bool) string {
	ext := path.Ext(name)
	if !lower {
		return ext
	}
	ext = strings.ToLower(ext)
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	return ext
}

// uniqueIn returns base+ext, or base-1+ext, base-2+ext… not yet used in taken (lower-case keys).
func uniqueIn(taken map[string]bool, base, ext string) string {
	n := base + ext
	for i := 1; taken[strings.ToLower(n)]; i++ {
		n = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	taken[strings.ToLower(n)] = true
	return n
}

// ----- plan -----

func (nameCleaner) Plan(ctx context.Context, p *PlanCtx) ([]*Action, error) {
	var acts []*Action
	folders, err := p.Folders(ctx)
	if err != nil {
		return nil, err
	}
	media, err := p.Media(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int64]scopeFolder{}
	for _, f := range folders {
		byID[f.ID] = f
	}
	baseDepth := 0 // depth of the chosen album (0 = library)
	if p.Folder != nil && !p.Folder.isRoot {
		baseDepth = strings.Count(p.Folder.rel, "/") + 1
	}

	// 1) album names
	renamed := map[string]string{} // "pathID|old rel" → new last segment
	// newRel shows a path with the planned album renames applied (for the preview only).
	newRel := func(pathID int64, rel string) string {
		segs := strings.Split(rel, "/")
		cur := ""
		for i, sgm := range segs {
			cur = path.Join(cur, sgm)
			if n, ok := renamed[fmt.Sprintf("%d|%s", pathID, cur)]; ok {
				segs[i] = n
			}
		}
		return strings.Join(segs, "/")
	}
	if p.Bool("albums") {
		var extra []string
		for _, w := range strings.Split(p.Str("remove_words"), ",") {
			if w = strings.TrimSpace(w); w != "" {
				extra = append(extra, w)
			}
		}
		onlyTop := p.Str("album_depth") != "all"
		// The first album level to clean: the chosen album itself, or the library's top albums.
		topDepth := baseDepth
		if topDepth == 0 {
			topDepth = 1
		}
		// names per directory (path_id + parent rel), for clash numbering
		siblings := map[string][]scopeFolder{}
		for _, f := range folders {
			dir := path.Dir(f.Rel)
			siblings[fmt.Sprintf("%d|%s", f.PathID, dir)] = append(siblings[fmt.Sprintf("%d|%s", f.PathID, dir)], f)
		}
		// Album scope: the chosen album's neighbours are outside the scope but still count for clashes.
		outside := map[string]bool{}
		if baseDepth > 0 {
			parent := path.Dir(p.Folder.rel)
			rows, err := p.App.db.QueryContext(ctx, `SELECT name FROM folders WHERE library_id=$1 AND path_id=$2 AND id<>$3
				AND rel_path = CASE WHEN $4='.' THEN name ELSE $4 || '/' || name END`, p.Lib.ID, p.Folder.pathID, p.Folder.id, parent)
			if err == nil {
				for rows.Next() {
					var n string
					rows.Scan(&n)
					outside[strings.ToLower(n)] = true
				}
				rows.Close()
			}
		}
		for _, list := range siblings {
			taken := map[string]bool{}
			if len(list) > 0 && list[0].Depth == baseDepth {
				for n := range outside {
					taken[n] = true
				}
			}
			type change struct {
				f    scopeFolder
				name string
			}
			var changes []change
			for _, f := range list {
				rename := f.Depth >= topDepth && (!onlyTop || f.Depth == topDepth)
				if !rename {
					taken[strings.ToLower(f.Name)] = true
					continue
				}
				n := cleanAlbumName(f.Name, p.Bool("translit"), extra)
				if n == "" {
					n = "Album"
				}
				if n == f.Name {
					taken[strings.ToLower(f.Name)] = true
					continue
				}
				changes = append(changes, change{f, n})
			}
			sort.Slice(changes, func(i, j int) bool { return changes[i].f.Name < changes[j].f.Name })
			for _, c := range changes {
				// Also avoid names already used on disk (folders Phos doesn't index, e.g. empty ones).
				parentAbs := filepath.Join(p.Lib.Root(c.f.PathID), filepath.FromSlash(path.Dir(c.f.Rel)))
				n := c.name
				for i := 1; taken[strings.ToLower(n)] || (exists(filepath.Join(parentAbs, n)) && !strings.EqualFold(n, c.f.Name)); i++ {
					n = fmt.Sprintf("%s-%d", c.name, i)
				}
				taken[strings.ToLower(n)] = true
				if n == c.f.Name {
					continue
				}
				acts = append(acts, &Action{Kind: actRenameFolder, FolderID: c.f.ID, Before: c.f.Rel,
					After: path.Join(path.Dir(c.f.Rel), n), Params: map[string]any{"name": n}})
				renamed[fmt.Sprintf("%d|%s", c.f.PathID, c.f.Rel)] = n
			}
		}
	}

	// 2) files: new names, and moves when flattening
	mode := p.Str("file_names")
	lowerExt := p.Bool("lower_ext")
	flatten := p.Bool("flatten")
	// destination folder for each file
	dest := func(m scopeMedia) int64 {
		if !flatten {
			return m.FolderID
		}
		f, ok := byID[m.FolderID]
		if !ok || f.Depth <= baseDepth+1 {
			return m.FolderID
		}
		// walk up to the album at depth baseDepth+1
		for f.Depth > baseDepth+1 {
			pf, ok := byID[f.ParentID]
			if !ok {
				break
			}
			f = pf
		}
		if baseDepth > 0 && f.Depth > baseDepth { // album scope: merge into the chosen album itself
			return p.Folder.id
		}
		return f.ID
	}
	if baseDepth > 0 && flatten {
		// in an album scope, flatten merges everything into that album
		dest = func(m scopeMedia) int64 { return p.Folder.id }
	}
	type plannedFile struct {
		m      scopeMedia
		dest   int64
		name   string
		base   string
		ext    string
		change bool
	}
	plan := make([]*plannedFile, 0, len(media))
	for i, m := range media {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		pf := &plannedFile{m: m, dest: dest(m), ext: normExt(m.Name, lowerExt)}
		pf.base = strings.TrimSuffix(m.Name, path.Ext(m.Name))
		switch mode {
		case "hash":
			h, err := sampleHash(m.Abs, m.Size)
			if err == nil {
				prefix := "ph-"
				if m.Kind == "video" {
					prefix = "vi-"
				}
				pf.base = prefix + h
			}
		case "date":
			var tm time.Time
			ok := false
			if m.Kind == "photo" {
				tm, ok = photoTaken(m.Abs)
			} else {
				tm, ok = videoTaken(ctx, p.App.cfg.FFprobe, m.Abs)
			}
			if !ok {
				tm = time.Unix(m.Mtime, 0)
			}
			pf.base = tm.Format("2006-01-02_15-04-05")
		}
		if i%200 == 0 {
			p.Progress(i, len(media))
		}
		plan = append(plan, pf)
	}
	// Names per destination folder: files that keep their name first, then the rest in order.
	taken := map[int64]map[string]bool{}
	get := func(id int64) map[string]bool {
		if taken[id] == nil {
			taken[id] = map[string]bool{}
		}
		return taken[id]
	}
	for _, pf := range plan {
		if pf.dest == pf.m.FolderID && pf.base+pf.ext == pf.m.Name {
			get(pf.dest)[strings.ToLower(pf.m.Name)] = true
			pf.name = pf.m.Name
		}
	}
	for _, pf := range plan {
		if pf.name != "" {
			continue
		}
		pf.name = uniqueIn(get(pf.dest), pf.base, pf.ext)
		pf.change = true
	}
	destRel := func(id int64) string {
		if f, ok := byID[id]; ok {
			return newRel(f.PathID, f.Rel)
		}
		if p.Folder != nil && p.Folder.id == id {
			return p.Folder.rel
		}
		return ""
	}
	for _, pf := range plan {
		if !pf.change {
			continue
		}
		a := &Action{MediaID: pf.m.ID, Before: pf.m.Rel, SizeBefore: pf.m.Size, SizeAfter: pf.m.Size}
		if pf.dest != pf.m.FolderID {
			a.Kind = actMoveMedia
			a.Params = map[string]any{"folder_id": pf.dest, "name": pf.name}
			a.After = path.Join(destRel(pf.dest), pf.name)
		} else {
			a.Kind = actRenameMedia
			a.Params = map[string]any{"name": pf.name}
			a.After = path.Join(newRel(pf.m.PathID, path.Dir(pf.m.Rel)), pf.name)
		}
		acts = append(acts, a)
	}
	p.Progress(len(media), len(media))
	return acts, nil
}

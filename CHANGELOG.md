# Changelog

All notable changes. Versions before 0.9.0 were released as **Atrium**.

## 0.12.0-dev (in progress)

### 2026-12-10
- **Security: HSTS.** Over HTTPS (also behind a proxy that sends `X-Forwarded-Proto: https`, such as Nginx Proxy Manager), Phos sends `Strict-Transport-Security: max-age=31536000`, so browsers stop using plain HTTP for it.
- **Security: Content Security Policy** on every response (scripts only from Phos, no inline scripts or eval, no framing by other sites; `blob:` only for HLS).
- **Fonts are served by Phos** (`web/fonts/`, SIL OFL) instead of Google Fonts: no third-party request when opening the app (privacy, works without internet), and no external stylesheet without Subresource Integrity.
- **Album filters:** next to the album count (library top level and albums with 6+ sub-albums), menus for **what the album holds** (photos only, videos only, photos and videos) and **size** (more than 50, 100 or 200), with counts. They combine with the A–Z rail and are remembered.
- **Streaming quality moved** from the top bar to avatar menu → **Display**, so the top bar is clean.
- **Video length is now one menu** after the type filters (instead of separate buttons), with bands: **< 1 min**, **1–3 min**, **3–5 min** and a new **> 5 min**, each showing only the videos of that length (before, they meant "up to"), and **Any length**. API: `len=lt1|1-3|3-5|gt5` replaces `maxdur`; `dur_counts` has the same keys.
- **Scan all on a schedule:** next to **Scan all**, a **Schedule** button scans every enabled library every N hours or once a day, besides each library's own schedule. API: `PUT /api/v1/admin/scan-schedule`.
- **Video joiner: join different kinds of video.** Selected videos that differ (codec, picture size, frame rate, sound) are now re-encoded into one H.264 MP4 instead of refused (option *Join different kinds of video by re-encoding*, on by default). Same-kind parts are still copied without re-encoding.
- **Join from the selection bar now waits for your approval**, like the Tools form: settings a request leaves out get the tool's defaults.
- **Tools on a selection:** select several albums and/or photos and videos, then **Tools**: every tool is offered and works on just the selection (albums with their sub-albums), not only the Album merger. Also for selected photos and videos, which had no Tools button. API: `scope_albums` / `scope_items` in a task's `params`.

### 2026-12-09
- **Ready for GitHub** ([Luis-Lourenco/phos](https://github.com/Luis-Lourenco/phos)): AGPL-3.0 licence, README with screenshots, identity artwork and a complete API reference, CONTRIBUTING and SECURITY guides, issue and pull request templates, and `go test` in CI.

### 2026-11-23
- **Low-quality video finder** (new tool): finds small, blocky, blurry or enlarged videos (and those with too few bits, when the picture agrees) and moves them into a *Low quality* album, in each album or one for the library, with Undo. The preview shows why for each one and has a Play button. Strictness: Relaxed / Normal / Strict. Picture checks are remembered (new table `video_checks`).
- Tools: a move can now go into an album that doesn't exist yet; Undo removes it again once empty.
- **Video length:** buttons **≤ 1 min / ≤ 3 min / ≤ 5 min** next to the filters show only the videos up to that length (tap again for all). When only videos show, they are sorted longest first; one tap switches to shortest first or name A–Z (remembered, also in Display, which can also sort everything by length).
- **Sound on/off in the player**, remembered per device (also the `m` key). Muted videos don't stop music playing in another app.
- **Video optimiser: largest bitrate 15 Mbps** (was a 5 Mbps target). It is now a ceiling: only videos above it are re-encoded for their bitrate, and a video re-encoded for another reason keeps about its own bitrate (more for HEVC/VP9/AV1 sources, less when the picture shrinks), so small old videos don't grow.
- **Photo optimiser: largest file size** (default 300 KB, also in the Album merger): bigger JPEGs get the highest quality down to 70 that fits, then fewer pixels until they fit. Photos only over the size limit (not over the pixel limit) are now optimised too.
- **Privacy PIN** (avatar menu → Privacy PIN): while signed in, Phos asks for a PIN after you've been away (as soon as you leave, or after 1–60 minutes). Enforced by the server (423 until unlocked); the password always works too.
- **Selection bar doesn't move the page any more:** it floats over it. On phones the count and ✕ replace the top bar and the actions replace the bottom bar. Taps in the first moment after it appears are ignored.
- **Page switcher at the top** too (‹ 2/7 ›, next to the filters).
- **No more zooming on phones:** double-tap zoom is off for buttons and forms (pinch still works), fields are 16 px on touch screens, and fields no longer get focus by themselves on touch screens (which opened the keyboard and zoomed).

### Earlier

Work in progress on the `dev` branch. 0.9.1-beta stays the current beta on `main`. (Called 0.10.0-dev until 2026-10-28; renumbered so a deployed build can be told apart.)

### Added
- **Tools** (Admin → Tools, or long-press an album → Tools): run a tool on a whole library or one album.
  - **Flow:** plan → preview (untick changes) → run → undo.
  - **Restarts:** tasks survive restarts and crashes.
  - **Old plans:** they skip files that changed since.
  - **Scans:** they wait while a tool is working.
- **Name cleaner:**
  - Album names: ASCII, versions and copy words removed, Cyrillic written in Latin letters, clashes numbered.
  - Optional merge of sub-albums.
  - File names: `ph-`/`vi-` + hash, or the date taken; lower-case extensions.
- **Photo optimiser:** photos over 3840 px scaled down, keeping their EXIF; WebP/BMP to JPEG.
- **Video optimiser:** videos to H.264 1080p ~5 Mbps + AAC: QSV → CPU decode + QSV → x264 → safe mode, with HDR tone-mapping.
- Both optimisers check every result, and originals go to the Bin. (They started as one *Media optimiser*; tasks made with it still work.)
- **Your own plugins** in `/plugins` (`plugin.json` + any program, JSON over stdin/stdout), with an example *Strip camera prefixes* plugin in Python. `python3` is now in the image.
- **Approval** per run: *Ask me first* (preview, then Run) or *Run automatically* (starts when the plan is ready; for big libraries after a volume snapshot). Remembered per tool.
- Tables `tasks` and `task_actions`.
- **Viewer zoom:**
  - Double-click / double-tap zooms in on the spot you point at, to its real pixels (at least 2.5×); again goes back.
  - Drag to look around, mouse wheel and pinch to zoom, Esc to leave.
  - Swipe pauses while zoomed.
  - Works on videos too, also while playing.
- **Slideshow button** in the viewer's top bar.
- **Selection bar on phones** has two rows: the count, Clear and close on top, and every action below as an icon with a short name, so nothing is cut off. **Tools** also works with several albums selected (it offers the Album merger).
- **A–Z rail in albums** with 6 or more sub-albums, not only on a library's top level. The letter is remembered per album.
- **Select albums and photos together:** long-press any album, photo or video, then tap more of either. The bar shows only the actions that fit.
- **Delete albums**: selected albums go to the Bin whole, with their sub-albums, as one entry each; Restore puts them back. Works together with selected photos and videos.
- **Move albums**, with everything inside them, into another album or to the top level of a library, also another library on another disk. Runs as a task with Undo; albums and files keep their ids. Photos and videos can now be moved to another library too.
- **Video joiner: browser-friendly.** The review player converts on the fly when the browser can't play a joined video, and after approval a follow-up Video optimiser task turns such videos into H.264 MP4 (same size, fitting bitrate, file date kept).
- **Video joiner: approve first.** Joined videos wait on the task page (Waiting for your approval): play each, then approve it (replaces the parts) or reject it (keeps the parts). Option to ignore file times and go by names and pictures.
- The photo and video optimisers keep the original file's date on the files they replace.
- **Video joiner:** finds recordings that old phones split into short parts (same format, back-to-back file times or counting names, matching pictures at the seams) and joins them without re-encoding. Also for selected videos (long-press → Join). The parts go to the Bin; Undo restores them.
- **Album merger: exact duplicates** option: identical files (same content, any name) are kept once while merging; the other copies go to the Bin, with Undo. Same-size files are compared by their first and last MiB first; only those that still match are read whole.
- **Album merger** (long-press albums → Merge, or Admin → Tools): merges several albums of a library into one, with an optional new name. Sub-albums are merged too (can be turned off), clashing file names get -1, -2, and emptied folders are removed. In the same task it can optimise the merged photos and videos. One Undo puts everything back.

### Fixed
- Transcoded playback stuck at "Starting transcode" (also released as 0.9.1-beta).
- The selection bars and the top bar scrolled away instead of staying at the top (a page-wide "no sideways scrolling" rule stopped them sticking). They now stay pinned at the top, centred.
- If a page still runs older web files than the server (a cached page, or a proxy such as Nginx Proxy Manager caching it), Phos notices on start and loads itself again from a fresh address. The page itself is sent with `X-Accel-Expires: 0` so nginx never caches it. The build stamp is shown next to the version (avatar menu, sidebar, Admin, `/healthz`).
- Album merger: *Remove exact duplicates* is now a checkbox.
- Browsers could keep using an older app after a rebuild with the same version number (for example on `dev`), so new buttons didn't appear. The web files are now stamped with a hash of their content.
- Lifting the finger after a long press could also select the album or item that moved under it, or swallow the next tap.

### Changed
- **Album and list header on one line:** kind · name · item count. Tap the name for a menu with Slideshow, Select, Rename / edit info, New cover and Tools. The Play and Random buttons are gone; their functions live in that menu and the viewer.
- **Filters** are the second line, and the selection bar (after a long press) is the third, staying under the top bar while scrolling. On phones it fits one row.
- **Sort and items per page** moved to avatar menu → **Display** (also under More on phones), saved per device.

## 0.9.1-beta — 2026-10-26

### Fixed
- Transcoded playback (3 Mbps / 1.5 Mbps, and files the browser can't play directly, such as MKV or HEVC) stopped at "Starting transcode" since 0.9.0, because of a naming clash in the player with the new translations.

## 0.9.0-beta — 2026-10-26

**Renamed to Phos.**

### Added
- New identity:
  - Lens φ icon, also as the browser-tab icon and iPhone home-screen icon.
  - "phos." wordmark and sign-in artwork.
  - Night theme with the Lamplight accent, and Sora for page titles.
- Interface in **English (UK)** and **Português (Portugal)**:
  - Follows the browser by default.
  - Each user can choose a language, saved on the server (`PUT /api/v1/me/prefs`).
- Per-user preferences table (`user_prefs`).
- Developer documentation in the README: architecture, code map, database schema, API reference.
- Git repository files: `.gitignore`, `.gitattributes`, `.editorconfig`, a CI workflow and this changelog.

### Fixed
- Album cards and album long-press were missing in 0.8.0–0.8.1, so Albums libraries showed an error.
- The A–Z rail no longer covers the toolbar and page header on phones.

### Changed
- Container, image and binary are now `phos`. The database keeps the name `atrium`, so existing data keeps working.
- "Trash" is called **Bin** ("Lixo" in Portuguese), and English uses British spelling ("Favourites").
- The session cookie was renamed to `phos_session`, so everyone signs in once after upgrading.

## 0.8.1-beta
- `.env` administrators can change their password in the app. The `.env` password comes back when the container is recreated or the `.env` password changes.

## 0.8.0-beta
- **User manager** (Admin → Users): add, edit, disable and delete users, set role and library access, reset passwords.
- `USERS` in `.env` now holds administrators only.
- Everyone can change their own password; a password change signs out other devices.
- Add to playlist / collection: pick several existing lists and/or create a new one in one step.

## 0.7.0-beta
- Long press (right-click on desktop) on items, albums and sub-albums, with a pinned action bar:
  - playlist, favourite, move, delete
  - rename, which writes the album's `.info`
- **Collections**: shared lists of albums.
- Damaged files and empty folders are hidden.
- Back after filtering leaves the album instead of undoing the filter.
- The A–Z rail is fixed to the right edge, shows only at the library root and remembers the letter per library.

## 0.6.x
- Previous and next photos preloaded in the viewer.
- Framed tiles.
- More page-size options: 50 to 500.

## 0.5.x
- Scan progress pill and album A–Z filter.
- The viewer closes when a video ends.
- **System page**: response times, database, disks, disk speed test.
- Smaller WebP thumbnails.
- Transcoding in a RAM disk, and PostgreSQL memory settings in `.env`.

## 0.4.x
- **Library manager** in the database: several folders per library, enable/disable, scan schedules, visibility.
- Photo and video counts on album covers.
- Full-screen viewer with fit modes.
- HLS streaming at 3 Mbps and 1.5 Mbps, including Safari/iPhone.
- Phone layout fixes, scroll restore on Back, version shown in the app.

## 0.1 – 0.3
- First releases:
  - Albums, Videos and Photos libraries, `.info` files with `skip` / `skip_dirs`.
  - Thumbnails with random album covers.
  - Favourites, global playlists, multi-select delete to `.trash`.
  - Quality filters (4K / FHD / HD / SD), pagination and A–Z jump.
  - Home Assistant scan API and webhook with an ETA from the last 5 percent steps.
  - Docker Compose with health checks, running as `PUID:PGID`, with Intel QSV transcoding.

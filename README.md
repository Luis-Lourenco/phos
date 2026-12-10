<p align="center">
  <img src="docs/identity.webp" width="900" alt="phos. Home photos and videos, in their best light. The φ lens icon in Lamplight gold on a dark card.">
</p>

<p align="center">
  <a href="https://github.com/Luis-Lourenco/phos/actions/workflows/ci.yml"><img src="https://github.com/Luis-Lourenco/phos/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-AGPL--3.0-F5B547" alt="Licence: AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white" alt="Go 1.24">
  <img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL 16">
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white" alt="Docker Compose">
  <img src="https://img.shields.io/badge/status-beta-F5B547" alt="Status: beta">
</p>

---

Phos is a lean, self-hosted media server for **your own photos and videos**. It reads the folders you already have, makes fast thumbnails, and gives every device in the house a quick grid, a full-screen viewer and on-the-fly video transcoding. There is no online metadata, no account outside your server and no database of film posters: just your files, an optional `.info` per folder, and PostgreSQL.

<p align="center">
  <img src="docs/screenshots/library.webp" width="900" alt="A Family Albums library: album cards with covers, photo counts and an A–Z rail">
</p>

## Features

- **Your folders, as they are.** Albums and sub-albums follow your folder tree; Videos and Photos libraries show everything as one list. Several folders and disks per library.
- **Fast on big collections.** One Go binary with the web app embedded, PostgreSQL for the index, WebP thumbnails. 320,000 files rescan in under 2 minutes.
- **Watch anywhere.** Direct play when the browser can, otherwise HLS at 3 or 1.5 Mbps with Intel QuickSync, VA-API or Raspberry Pi hardware, including Safari and iPhone.
- **Made for phones too.** Long-press to select albums and photos together, swipe through the viewer, double-tap to zoom photos and videos, sound on/off remembered.
- **Find things.** Filters by type and quality (4K / Full HD / HD / SD), sort by name or video length, a video length menu (< 1 · 1–3 · 3–5 · > 5 min), an A–Z rail, favourites, playlists and collections.
- **Tools with a preview and Undo.** Clean up names, merge albums, move albums between libraries and disks, shrink photos (≤ 300 KB), re-encode videos, join split recordings, find low-quality videos. Or write your own plugin in any language.
- **Family-friendly.** Users with their own libraries, a privacy PIN, a Bin with restore, English (UK) and Português (Portugal).
- **Runs at home.** Docker Compose with health checks and `PUID:PGID`, a System page with live timings, and a Home Assistant scan API and webhook.

## Screenshots

| Album | Viewer |
|---|---|
| <img src="docs/screenshots/album.webp" alt="An album: photo grid with favourites, filters and the album's year and place"> | <img src="docs/screenshots/viewer.webp" alt="The full-screen viewer with slideshow, favourite and fit controls"> |
| **Videos, sorted by length** | **A tool's preview, before anything changes** |
| <img src="docs/screenshots/videos.webp" alt="A Videos library sorted longest first, with the 1, 3 and 5 minute buttons"> | <img src="docs/screenshots/task.webp" alt="The Low-quality video finder's preview: each video with the reasons and a Play button"> |
| **Tools** | **System & performance** |
| <img src="docs/screenshots/tools.webp" alt="The Tools page with the built-in tools and an example plugin"> | <img src="docs/screenshots/system.webp" alt="The System page: response times, database, memory and load"> |

<p align="center">
  <img src="docs/screenshots/phone.webp" width="760" alt="Phos on a phone: an album, the Videos library with length buttons, and three photos selected with the action bar at the bottom">
</p>

<sub>The sample photos in the screenshots are generated landscapes and public-domain test images.</sub>

> Phos was called **Atrium** up to 0.8.1. See [Upgrading from Atrium](#upgrading-from-atrium-08x--09).

## Contents

**Using Phos**
[Quick start](#quick-start) ·
[Upgrading from Atrium](#upgrading-from-atrium-08x--09) ·
[Libraries](#libraries) ·
[.info files](#info-files) ·
[Browsing and selecting](#browsing-and-selecting) ·
[Users](#users) ·
[Language](#language) ·
[Streaming](#streaming) ·
[Bin](#bin) ·
[Tools](#tools) ·
[System page](#system-page)

**Running Phos**
[Configuration](#configuration-env) ·
[Proxmox LXC + Intel iGPU](#proxmox-lxc-debian-11--intel-igpu) ·
[Raspberry Pi](#raspberry-pi) ·
[Using more RAM](#using-more-ram) ·
[Home Assistant](#home-assistant) ·
[Backups](#backups)

**Developing Phos**
[Architecture](#architecture) ·
[Code map](#code-map) ·
[Database schema](#database-schema) ·
[How things work](#how-things-work) ·
[Frontend](#frontend) ·
[Translations](#translations) ·
[Writing a plugin](#writing-a-plugin) ·
[Local development](#local-development) ·
[Conventions](#conventions) ·
[API reference](#api-reference) ·
[Contributing](#contributing) ·
[Licence](#licence)

---

# Using Phos

## Quick start

You need a Linux machine with Docker and Docker Compose, and your photos and videos in a folder on it.

```bash
git clone https://github.com/Luis-Lourenco/phos.git
cd phos
cp .env.example .env
nano .env                       # MEDIA_DIR, USERS, POSTGRES_PASSWORD, API_KEY
mkdir -p data pgdata
docker compose up -d --build
docker compose ps               # both services should become "healthy"
```

Open `http://<server>:8080` and sign in with an administrator from `USERS`. Go to **Admin → Libraries & scan → Add library**, pick one or more folders and save. The first scan starts right away.

The first scan of a big library takes a while; thumbnails are the slow part (about half of the progress bar). For scale: about 82,000 thumbnails take around 25 minutes on an Intel N-series box. Rescans only touch new or changed files, so 320,000 files rescan in under 2 minutes.

**Updating:** `git pull && docker compose up -d --build`. Your `.env`, `data/` and `pgdata/` are never touched by an update. After an update the open app notices the new version and reloads itself once.

## Upgrading from Atrium (0.8.x → 0.9)

The app, image and containers are now called **phos**. Your data is kept: the database keeps its internal name `atrium`, and `data/` and `pgdata/` are the same folders.

1. In the old folder, stop the old containers first: `docker compose down`.
   The new compose file uses new container names, so it can't stop the old ones for you.
2. Unzip Phos into the **same folder**, keeping your `.env`, `data/` and `pgdata/`. Or move those three into the new `phos` folder.
3. Run `docker compose up -d --build`.

Everyone signs in once more after the upgrade, because the session cookie was renamed. The Home Assistant API paths are unchanged.

0.9 also restores the album cards and album long-press, which went missing in 0.8.0 and 0.8.1.

## Libraries

Libraries are managed in **Admin → Libraries & scan**.

| View | What you see |
|---|---|
| **Albums** | Your folder tree: `library / album / sub-album / …`. Each album shows a random cover from inside it (or `cover:` from `.info`) and its photo and video counts. |
| **Videos** | Every video in the library as one list, filterable by 4K / Full HD / HD / SD. |
| **Photos** | Every photo in the library as one list. |

- **Several folders per library.** Their contents are merged at the library root, for example `/media/family` and `/media2/old-family` become one *Family* library.
- **Enabled switch.** A disabled library is hidden from everyone and never scanned. Its index is kept, so turning it back on is instant.
- **Scheduled scan.** Off, every N hours (1–720), or once a day at a chosen hour (container `TZ`). Scans run one at a time; others wait in a queue.
- **Scan all on a schedule.** Next to **Scan all** (Admin → Libraries & scan), **Schedule** scans every enabled library, one after the other, every N hours or once a day. It works alongside each library's own schedule; a library already scanning or waiting isn't queued twice.
- **Who can see it.** Everyone, or selected users. Admins always see every library.
- **Safety.** A scan refuses to run if one of the library's folders is missing, or is empty while items were indexed (an unmounted disk). That way favourites and lists are never wiped by accident.
- **Delete** removes the library from Phos (index, thumbnails, favourites and list entries). **Files on disk are never touched.**

Damaged or unreadable files and empty folders are hidden automatically.

## `.info` files

An optional `.info` file in any folder adds details. Every field is optional; missing ones fall back to the folder name, and no cover means a random image.

```yaml
title: Algarve Summer          # display name (the folder keeps its own name)
year: 2019
location: Lagos, Portugal
tags: [beach, family, holiday]
cover: IMG_20190714_1832.jpg
description: Two weeks in the south.

# Skipping
skip: true                     # ignore this folder and everything below it
skip_dirs: [Raw, Edits]        # ignore these sub-folders (alias: skip_albums)
```

Admins can also edit this from the app: long-press an album → **Rename**. Phos writes the `.info` for you and keeps `cover`, `skip` and `skip_dirs` as they were.

Folders starting with `.` or `@` (for example `.trash` and `@eaDir`) are always skipped.

## Browsing and selecting

- **Page header** is one line: the kind on the left (Album, Library, Playlist…), the name in the centre and the item count on the right. **Tap the name** for the page menu: Slideshow, Select items, Rename / edit info, New random cover and Tools.
- **Filters** (All, Photos, Videos, 4K…) sit on the second line, with a short page switcher (‹ 2/7 ›) on its right when there is more than one page (the full one is still at the bottom). Filters and pages don't add history steps, so Back leaves the album instead of undoing a filter.
- **Low-quality video finder** (Admin → Tools, or long-press an album → Tools): finds videos that look bad and moves them into a **Low quality** album (inside each video's album, or one album at the top of the library), with Undo. Before anything moves, the preview lists each video with why it was picked and what was measured, and a Play button to check it (swipe through all of them in the viewer); untick the ones to keep. A video is picked for any of:
  - **Low resolution:** under 360p (Relaxed: 240p, Strict: 576p, so 480p counts too).
  - **Few bits for its size:** too little data per pixel (HEVC/VP9/AV1 get credit for doing more with less). When the picture was looked at and looks fine, this alone doesn't count, since simple scenes need few bits.
  - **Blocky:** compression squares show. Phos compares the jumps across the codec's 8-pixel borders with the jumps inside them (1.0 = clean; Normal flags 1.35 and up).
  - **Blurry or enlarged:** the picture has much less real detail than the file's size, e.g. 360p saved as 1080p, or out of focus throughout. Rows and columns of a few frames go through an FFT; where the fine-detail energy ends gives the picture's real size in lines (Normal flags under 420p when that is also well below the file's own size).
  Look at the picture (on by default) checks 3–8 frames per video, a few videos at a time, and keeps the results (table `video_checks`), so running it again, e.g. with another strictness, is quick. Videos already in the Low quality album are left alone.
- **Video length:** after the type filters, a **length menu** offers **< 1 min**, **1–3 min**, **3–5 min** and **> 5 min**, each with how many videos it holds. Choosing one shows only the videos of that length (under 1 minute, from 1 up to 3, from 3 up to 5, 5 minutes and longer); **Any length** shows everything again. On phones it opens the phone's own picker. While only videos show (Videos or a quality filter, a length button, a Videos library), the grid is sorted by length, **longest first**; the button next to them switches to shortest first and to name A–Z, remembered per device (also in Display). The A–Z rail is hidden while sorted by length.
- **Sort** (A–Z / Z–A) and **items per page** (50 to 500) are under avatar menu → **Display** (on phones also in **More**), saved on that device. A `?sort=` in a link still wins.
- The **A–Z rail** appears on a library's top level and in any album with 6 or more sub-albums. It stays on the right edge and remembers the letter per library top level and per album.
- **Album filters** sit next to the album count in the same places: **what the album holds** (all albums · photos only · videos only · photos and videos) and **how big it is** (any size · more than 50 · 100 · 200 photos and videos, sub-albums included). Each choice shows how many albums match; they combine with the A–Z letter, are remembered like it, and **Show all** clears them.
- **Back** returns to the same scroll position.
- **Long press** a photo, video or album (right-click on a computer) to start selecting, then tap to add more. The selection bar floats over the page, so nothing moves under your finger: on a phone the count and ✕ take the place of the top bar and the actions the place of the bottom bar; on a computer it floats at the top centre. A tap in the first moment after it appears is ignored. Albums and photos/videos can be selected together. The bar only shows what fits the selection:

  | Selected | Actions |
  |---|---|
  | photos / videos | add to playlist, favourite, **move**, **tools**, delete; two or more videos: **join** |
  | albums | add to collection, **move**, **delete**, **tools**; two or more: **merge** (also under Tools); one: rename / edit info, new cover |
  | both | add to playlist and favourite (for the photos and videos), add to collection (for the albums), **move**, **tools** and **delete** (all of it) |

- **Delete** (admins) moves photos and videos to the Bin one by one, and each album whole, with its sub-albums, as one Bin entry (shown with its cover and item count). Restoring an album puts the folder back and indexes it again; its photos get new ids, as with any restore.
- **Move** (admins) opens a picker with every library: choose an album, or the **top level** of a library. Photos and videos move straight away. Albums move with everything inside them, also to another library or another disk, as a task you can undo in Admin → Tools. Albums and files keep their Phos ids, so favourites, playlists and collections stay attached. Big moves across disks continue in the background.
- **Add to playlist / collection** opens a picker. Tick one or more existing lists and/or type a name to create a new one; everything is added in one go.
- **Lists**: *collections* are shared lists of albums, and *playlists* are shared lists of photos and videos.
- **Viewer**: full screen with arrows, swipe on phones, a details panel (`i`), fit modes (`z`: Fit, Fill, Stretch, Original size) and the previous and next two photos preloaded. Videos close the viewer when they end.
- **Zoom**: on a computer:
  - **Double-click** a photo to zoom in on that spot, to its real pixels (at least 2.5×, up to 8×). Double-click again to go back.
  - **Drag** to look around, use the **mouse wheel** (or trackpad pinch) to zoom, and **Esc** to leave the zoom.

  On the phone:
  - **Double-tap** to zoom in and out, **pinch** to zoom, and drag with one finger.
  - Swiping to the next photo pauses while zoomed.

  Zoom works the same on **videos**, also while they play and while transcoding. The video stays in its frame under the controls.

## Users

- `USERS` in `.env` holds the **administrators**. They show a `.env` badge, and their role can only be changed in `.env`.
- Their **password can be changed in the app** (avatar menu → Change password, or Admin → Users → Password). That password lasts until the container is **recreated** (`docker compose up -d --build`) or the `.env` password is edited. Then the `.env` password works again, so you can never be locked out. A plain restart or a reboot keeps the in-app password.
- **Admin → Users** manages everyone else:
  - **Add**: name, password (8 or more characters), role (User or Admin), and access to all libraries or only ticked ones.
  - **Edit**: change role or libraries, set a new password, or turn the account off. A new password or a disabled account signs that user out on every device.
  - **Delete**: removes the account and its favourites. Photos, playlists and collections stay.
- Everyone can change their own password from the avatar menu.
- Passwords are stored hashed (PBKDF2-SHA256, 210,000 rounds).

### Privacy PIN

Anyone can turn on a **PIN** (4 to 8 digits) under the avatar menu → **Privacy PIN** (on a phone, also under **More**). While you stay signed in, Phos then shows a PIN screen:

- **When:** after you've been away for the chosen time (**as soon as you leave**, 1, 5, 15 or 60 minutes), measured both from leaving the app and from the last touch, click or key. Watching a video doesn't count as away. **Lock now** in the avatar menu locks straight away.
- **Enforced by the server:** a short-lived *unlock* cookie, renewed while you use Phos, must go with every API call; without it the API answers `423 Locked`, photos, thumbnails and streams included. "As soon as you leave" also covers the screen at once, so the phone's app switcher shows no photos.
- **Wrong PINs:** after 5 wrong tries you wait 30 seconds; after 10 you're signed out and need the password.
- **Forgot it:** *Sign out* on the PIN screen, then sign in with the password (which always unlocks).
- Setting, changing or removing the PIN needs your password; changing only the lock time doesn't. The PIN is stored hashed like passwords, per user (also for `.env` admins). Home Assistant's API key isn't affected.

## Language

The interface is in **English (UK)** and **Português (Portugal)**. By default it follows the browser: any Portuguese browser gets Portuguese, and everything else gets British English. Each user can pick a language under the avatar menu → **Language** (on a phone, also under **More**). The choice is saved on the server, so it follows the user to every device. **Automatic** goes back to following the browser.

## Streaming

| Quality | How |
|---|---|
| **Original** | The file is streamed as-is with HTTP range seeking. Used when the browser can play it (MP4/MOV/WebM with H.264, VP9 or AV1). |
| **3 Mbps · 720p** / **1.5 Mbps · 480p** | Transcoded on the fly to H.264/AAC **HLS** (4-second segments in a RAM disk). Played natively on Safari/iPhone and with the bundled hls.js elsewhere. |

**Sound on/off:** the speaker button in the player (or the `m` key) mutes or unmutes, and the choice is remembered on that device for every video. A muted video doesn't take over the phone's sound, so music from another app keeps playing.

- Seeking inside the part already transcoded is instant; seeking further ahead restarts the transcode at that point.
- Files the browser can't play (for example HEVC in MKV) switch to 3 Mbps automatically.
- Each device remembers its default quality (avatar menu → **Display** → *Streaming quality*, or More on phones), and the player can switch per video.
- `MAX_TRANSCODES` limits how many run at once. When the limit is hit, the oldest session stops.

## Bin

Admins can select and delete. Files are **moved** to `<library folder>/.trash/<token>/<original path>`, never deleted straight away. **Admin → Bin** restores them or deletes them for good. Anything older than `TRASH_DAYS` is removed hourly.

## Tools

**Admin → Tools** runs a tool on a **whole library** or on **one album with its sub-albums**. You can also long-press an album and choose **Tools**, or select **several albums and/or photos and videos** and choose **Tools**: then the tool works on that selection only (albums with their sub-albums). The Album merger needs two or more albums; the Video joiner needs two or more videos.

Every run works the same way:

1. **Plan.** The tool looks at the files and makes a list of changes. Nothing is touched yet.
2. **Preview.** You see every change, before → after, with sizes. Untick anything you want to leave out.
3. **Run.** Phos applies the changes itself and keeps its index in step, so favourites, playlists and collections stay attached.
4. **Undo**, at any time later. Renames and moves are reversed; replaced originals come back from the Bin (until it's emptied).

**Approval:** choose per run in the form.
- **Ask me first** (default): stop at the preview and wait for **Run**.
- **Run automatically**: start as soon as the plan is ready. This is meant for big libraries, ideally after a volume snapshot (ZFS/LVM/Proxmox). The plan stays visible and Undo still works.
- The form remembers the last choice per tool on each device.

More safeguards:
- **Restarts:** a run survives a restart or crash and carries on where it stopped.
- **Old plans:** a plan made earlier never touches files that changed since; those changes are skipped as "changed since the plan".
- **Scans:** scans of that library wait while a tool is changing it.

### Name cleaner

| Setting | What it does |
|---|---|
| Clean album names | Plain ASCII (Férias → Ferias); versions (V1, V_3, v1.5) and copy words (copy, cópia, nova pasta, new folder…) removed; clashes numbered `-1`, `-2`. |
| Which albums | Top albums only (default), or every level. When you run it on one album, that album's own name is cleaned too. |
| Write Cyrillic in Latin letters | Отпуск → Otpusk, Київ → Kyiv. Ukrainian rules when the name has і/ї/є/ґ, otherwise Russian. Not a translation. |
| Also remove these words | Your own list, comma separated. |
| Merge sub-albums into their album | Every file in a sub-album moves up into its top album (or into the chosen album). Clashes get `-1`, `-2`. Emptied folders are removed. |
| File names | **Keep**; **hash**: `ph-1a2b3c4d.jpg` / `vi-1a2b3c4d.mp4` from the file contents (size + first and last MiB); **date**: `2019-07-14_18-32-05.jpg` from the photo's EXIF or the video's creation time, else the file date. |
| Lower-case extensions | `.JPG` → `.jpg`, `.jpeg` → `.jpg`. |

### Video joiner

Old phones often saved one recording as several short files (a 60 s clip as six 10 s parts). The Video joiner glues them back into one video, **without re-encoding** (ffmpeg concat with the streams copied), so it is fast and loses no quality.

- **On a library or album** (Admin → Tools, or long-press an album → Tools): in each album, videos are chained when
  - they have exactly the same format (codec, profile, size, frame rate, colour format, rotation, sound), and
  - the next one starts where the previous ended (by file times, within *Largest pause between parts*, default 5 s), or their names count up (`VID_0009` → `VID_0010`, can be turned off), and
  - with *Check that the pictures continue* (on by default), the last frame of a part looks like the first frame of the next (a 32×18 grey thumbnail of each, average difference at most 22 of 255).
- **On selected videos:** long-press videos, tap **Join**. They are joined in recording order, with no time or picture check. When they are the same kind, the parts are copied as they are (fast, lossless). When they differ (another codec, picture size or frame rate, or one has no sound), they are **re-encoded into one H.264/AAC MP4**: the largest picture (up to 1080p) and the highest frame rate (up to 60), with black bars for smaller or differently shaped parts and silence where a part has no sound. The preview says what differs. Turn off *Join different kinds of video by re-encoding* to refuse such joins instead. Videos the tool finds by itself are only ever joined when they are the same kind.
- *Use the files' times* can be turned off when the dates aren't reliable (files copied, or changed by other programs). Then videos are taken in name order and the names and the picture check decide.
- **Then make it play in every browser** (on by default): once a joined video is in the album (approved, or straight away without the check), Phos starts a *Video optimiser* task for it that runs by itself and only changes the format when browsers can't play it (for example MPEG-4 in `.3gp`): H.264 + AAC MP4, same picture size, a bitrate that fits it (about 1.3× the original, 400 kbps at least, never more than the optimiser's setting scaled to the picture). It can be undone on its own.
- While checking, **Play** uses the normal player: if the browser can't play the file, it switches to the 3 Mbps conversion (also selectable in the player).
- **Check each joined video first** (on by default): the task ends in **Waiting for your approval**. Each joined video waits in a hidden `.phos-review` folder of the library (nothing in the album changes yet). On the task page, **Play** it, then **Approve** (it replaces the parts) or **Reject** (it is thrown away, the parts stay); or Approve all / Reject all. Undo or removing the task rejects whatever still waits.
- The result must be as long as the parts together (within 2% or 1.5 s). It replaces the first part (same Phos item, so favourites and playlists stay), keeps its name and container, and gets the date of the last part. All parts go to the Bin; Undo puts them back.

### Album mover

Not on the Tools page: it runs when you **Move** selected albums. Each album folder moves on disk (renamed, or copied and then removed when the destination is on another disk) and in the index, with its sub-albums. A name already used at the destination gets `-1`, `-2`. An album selected together with an album inside it moves once, with its parent. Undo moves every album back.

### Album merger

Long-press two or more albums and tap **Merge**, or open **Admin → Tools → Album merger** and add albums from the search list. Tick the album to merge into; every other album's files move into it.

| Setting | Default | What it does |
|---|---|---|
| New name for the merged album | empty | Renames the album you merge into. Empty keeps its name. |
| Also merge their sub-albums | on | Files in sub-albums move up into the merged album too. Off: only the albums' own files move, and their sub-albums stay where they are. |
| Remove exact duplicates | off | When ticked, files with the same content, whatever their names, are kept once. Checked in three steps: same size; then the same first and last MiB (quick, rules out most same-size files); only then the whole file is read and compared by SHA-256, so nothing is binned unless it is truly identical. The copy already in the album you merge into wins, then the first in album order. The preview shows each copy with `= <the file it duplicates>`; Undo brings them back. |
| Optimise photos / Largest side | on / 3840 px | Same as the Photo optimiser (JPEG quality 90, WebP/BMP to JPEG). |
| Optimise videos / size / largest bitrate | on / 1080 / 15 Mbps | Same as the Video optimiser, only for videos that need it. |

- Albums can sit anywhere in the same library, also inside each other (merge a parent into its sub-album or the other way round).
- Clashing file names get `-1`, `-2`; names already in the folder on disk count too.
- Moves run first, then the optimising, which expects each file at its new place. Undo runs backwards: originals come back from the Bin, then the files go back to their albums and the old names.
- Emptied folders are removed. A folder that still holds other files (for example an `.info` or a text file) stays on disk, hidden in Phos because it has no photos or videos.
- An album that is merged away and then brought back by Undo gets a new id, so it has to be added to its collections again.

### Photo optimiser

| Setting | Default | What it does |
|---|---|---|
| Largest photo side | 3840 px | Larger photos are scaled down. JPEGs keep their EXIF (date, camera, GPS) and are turned upright. |
| JPEG quality | 90 | The quality used when the photo fits anyway. |
| Largest file size | 300 KB | `0` = no limit. A JPEG over this size is saved again: first the highest quality from 90 down to 70 that fits, then, if even 70 is too big, 15% fewer pixels per step (never below 800 px on the long side) until it fits. EXIF (date, camera, GPS) is kept. PNG files are left alone. |
| Turn WebP and BMP into JPEG | on | |

### Video optimiser

| Setting | Default | What it does |
|---|---|---|
| Video size | 1080 | H.264 + AAC in MP4. "1080" limits the shorter side, so portrait videos become 1080×1920. AAC audio is copied as is. |
| Largest video bitrate | 15 Mbps | A **ceiling**, not a goal. Videos above it (with 10% slack) are re-encoded. A video re-encoded for another reason gets about what it had: 1.2× its bitrate (1.6× coming from HEVC, VP9 or AV1, which pack more per bit), lowered with the pixel count when the picture shrinks, never above 15 Mbps and never below 2 Mbps for Full HD (less for smaller pictures, at least 0.4 Mbps). |
| Which videos | only when needed | Needed means: not H.264, not MP4, audio not AAC, bigger than the size, or above the largest bitrate. |

Video encodes try the fastest way first and fall back when one fails:
- **Intel QSV:** GPU decode + scale + encode → CPU decode + GPU encode → x264 → a "safe" x264 mode.
- **Rotated videos** skip the full-GPU step.
- **HDR (PQ/HLG)** is tone-mapped to normal colours (zscale + Hable) before encoding.

Replaced photos and videos keep the original file's date. Every result is checked before it replaces the original: it must be H.264, as long as the original (within 2% or 1.5 s), upright, the expected size, and decode in the middle. The original goes to the Bin, and the Phos item keeps its id. Encodes run at low priority (`nice 10`), one video and one photo at a time.

The two optimisers were one *Media optimiser* in early 0.10 dev builds. Tasks made with it still show, run and undo; new runs use the two separate tools.

### Your own plugins

Put a folder with a `plugin.json` into `./plugins` on the host (mounted read-only at `/plugins`) and press **Reload plugins**. The included **Strip camera prefixes** plugin (`IMG_1234.jpg` → `1234.jpg`) is a complete example in Python. See [Writing a plugin](#writing-a-plugin).

## System page

**Admin → System** shows live numbers, refreshed every 5 seconds:

- API and thumbnail response times: average, median, p95, requests per minute and errors over the last 15 minutes.
- PostgreSQL ping, size, cache hit rate, connections and table sizes.
- Disk use for the data and media folders, plus a **disk read speed test**.
- Thumbnail cache size, memory, load, active transcodes and uptime.

Thumbnails are 400 px **WebP** at quality 72 by default, about 10–15 KB each. Change `THUMB_FORMAT`, `THUMB_SIZE` or `THUMB_QUALITY` in `.env`, then press **Rebuild all thumbnails**.

---

# Running Phos

## Configuration (.env)

| Variable | Default | What it does |
|---|---|---|
| `PUID` / `PGID` | `1000` | User and group the app runs as. They must be able to read your media, and write to it for Delete → bin and `.info` editing. |
| `MEDIA_DIR` (`MEDIA_DIR_2`, …) | — | Host folders mounted at `/media` (`/media2`, …). Extra disks need their line uncommented in `docker-compose.yml`. |
| `MEDIA_ROOTS` | `/media` | Container folders the library manager can browse, e.g. `/media,/media2`. A relative entry such as `Photos` means `/media/Photos`. |
| `USERS` | — | Administrators only: `name:password;name2:password2`. Other users are managed in Admin → Users. |
| `LIBRARIES` | — | Optional, first start only: `slug\|Name\|view\|/media/a,/media/b;...` |
| `HWACCEL` | `none` | `qsv` (Intel), `vaapi`, `v4l2m2m` (Raspberry Pi) or `none`. Falls back to CPU if the GPU encode fails. |
| `RENDER_DEVICE` | `/dev/dri/renderD128` | GPU device for QSV / VA-API. |
| `MAX_TRANSCODES` | `2` | Simultaneous transcodes. |
| `THUMB_WORKERS` / `PROBE_WORKERS` | `4` / `4` | Parallel thumbnail and ffprobe jobs during a scan. |
| `THUMB_FORMAT` / `THUMB_SIZE` / `THUMB_QUALITY` | `webp` / `400` / `72` | Thumbnail format, longest side in px (120–1200) and quality (30–95). |
| `TRASH_DAYS` | `30` | Days before files in the bin are removed for good. |
| `API_KEY` | — | Key for the scan API (`X-Api-Key` header). |
| `HA_WEBHOOK_URL` | — | Optional URL that receives scan events. |
| `SCAN_ON_START` | `false` | `true` scans every library when the container starts. |
| `SESSION_SECRET` | generated | Signs login cookies. If empty, one is generated once and kept in `data/session.secret`. |
| `COOKIE_SECURE` | `false` | `true` when Phos is only reached over HTTPS (reverse proxy). |
| `TZ` | `Europe/Lisbon` | Time zone for scheduled scans and logs. |
| `POSTGRES_USER` / `_PASSWORD` / `_DB` | `atrium` | Database credentials. The `atrium` default is kept so existing databases keep working. |
| `PG_SHARED_BUFFERS`, `PG_CACHE_SIZE`, `PG_WORK_MEM`, `PG_MAINT_WORK_MEM`, `PG_SHM_SIZE` | small | PostgreSQL memory. See [Using more RAM](#using-more-ram). |
| `TRANSCODE_RAM` | `1g` | Size of the RAM disk for HLS segments. |
| `HTTP_PORT` | `8080` | Port published on the host. |
| `PLUGINS_DIR_HOST` | `./plugins` | Host folder with your own Tools plugins, mounted read-only at `/plugins` (`PLUGINS_DIR` inside). |

## Proxmox LXC (Debian 11) + Intel iGPU

**1. Pass the GPU into the LXC** (on the Proxmox host).

On Proxmox 8.2 or later, open the container's *Resources → Add → Device Passthrough*. Add `/dev/dri/renderD128` with **GID in CT** set to the `render` group inside the LXC (`getent group render`, usually `104` or `106`). Or add this to `/etc/pve/lxc/<ID>.conf`:

```
dev0: /dev/dri/renderD128,gid=104
```

On older Proxmox, add this to `/etc/pve/lxc/<ID>.conf` instead:

```
lxc.cgroup2.devices.allow: c 226:0 rwm
lxc.cgroup2.devices.allow: c 226:128 rwm
lxc.mount.entry: /dev/dri dev/dri none bind,optional,create=dir
```

For Docker inside the LXC, enable **Options → Features → nesting** (and **keyctl** for unprivileged containers), then restart the LXC.

**2. Get the media into the LXC:** `mp0: /tank/media,mp=/mnt/media`. In an **unprivileged** LXC, host uid `101000` is uid `1000` inside, so for `PUID=1000` the media should be owned by `101000:101000` on the host.

**3. Install Docker in the LXC:** `curl -fsSL https://get.docker.com | sh`, then check that `ls -l /dev/dri` shows `renderD128`.

**4. Check QuickSync:**

```bash
docker compose exec phos /usr/lib/jellyfin-ffmpeg/vainfo --display drm --device /dev/dri/renderD128
```

You should see `VAProfileH264…` entries with `VAEntrypointEncSlice`. If QSV fails, try `HWACCEL=vaapi`. The container finds the group that owns the render device by itself, so no `group_add` is needed.

## Raspberry Pi

Set `HWACCEL=v4l2m2m`, and in `docker-compose.yml` replace the `/dev/dri` device with `/dev/video10`, `/dev/video11` and `/dev/video12`. The Pi 4 has a hardware H.264 encoder; the Pi 5 does not, so use `none` and keep `MAX_TRANSCODES=1` there.

## Using more RAM

For example, on a 16 GB box:

```env
PG_SHARED_BUFFERS=2GB
PG_CACHE_SIZE=8GB
PG_WORK_MEM=64MB
PG_MAINT_WORK_MEM=1GB
PG_SHM_SIZE=2560mb      # a bit above shared_buffers
TRANSCODE_RAM=2g        # RAM disk for transcoded segments
THUMB_WORKERS=8         # up to your CPU core count
```

Then run `docker compose up -d`. Transcoding memory stays bounded:

- ffmpeg pauses when it is about 4 minutes ahead of the player.
- Segments more than about 2 minutes behind the player are dropped; a long seek back restarts the transcode.
- Idle sessions end after 5 minutes.
- Each transcode uses at most about 200 MB.

## Home Assistant

```yaml
# configuration.yaml
rest:
  - resource: http://phos.lan:8080/api/v1/scan/status
    headers:
      X-Api-Key: !secret phos_api_key
    scan_interval: 10
    sensor:
      - name: Phos scan
        value_template: "{{ value_json.state }}"
        json_attributes: [library, library_name, phase, percent, files_done, files_total, eta_seconds, last_steps]

rest_command:
  phos_scan_all:
    url: http://phos.lan:8080/api/v1/scan/all
    method: POST
    headers:
      X-Api-Key: !secret phos_api_key
```

`HA_WEBHOOK_URL` (for example `http://homeassistant:8123/api/webhook/phos`) receives `scan.started`, `scan.progress` (every 1%), `scan.finished`, `scan.failed` and `scan.cancelled`:

```json
{ "event": "scan.progress", "status": { "state": "scanning", "library": "videos", "phase": "probe",
  "percent": 62.4, "files_done": 30086, "files_total": 48215, "eta_seconds": 842, "last_steps": [ ... ] } }
```

`eta_seconds` is the average time of the last 5 one-percent steps × the percent remaining.

## Backups

Back up `pgdata/` (favourites, lists, users, album edits) and `.env`. `data/thumbs` can always be regenerated, and the index rebuilds itself from disk with a scan.

---

# Developing Phos

## Architecture

```mermaid
flowchart LR
  subgraph Clients
    B[Browser / iPhone<br>web/app.js]
    HA[Home Assistant]
  end
  subgraph phos["phos container (Go)"]
    R[HTTP router + auth<br>main.go · auth.go]
    API[JSON API<br>api.go · edit.go · collections.go · users.go · library.go · trash.go]
    MED[Originals & thumbnails<br>media.go]
    HLS[HLS manager<br>hls.go · transcode.go]
    SC[Scanner + scheduler<br>scanner.go · info.go · library.go]
    MET[Metrics<br>metrics.go]
  end
  PG[(PostgreSQL 16)]
  FS[/Media folders<br>/media…/]
  TH[/data/thumbs/]
  TMP[/transcode tmpfs/]
  FF[[ffmpeg / ffprobe<br>jellyfin-ffmpeg]]

  B -- cookie --> R
  HA -- X-Api-Key --> R
  R --> API & MED & HLS & MET
  API --> PG
  SC --> PG
  SC --> FS
  SC --> FF
  SC --> TH
  MED --> FS & TH
  HLS --> FF --> TMP
  SC -. webhook .-> HA
```

Everything is one process. The scanner, scheduler, bin purge, database ping and HLS reaper are goroutines started in `main()`. The web app is embedded with `//go:embed web` and served with stamped URLs (`?v=<version>-<hash of app.js, app.css, i18n.js>`), so browsers pick up new files after every rebuild, even when the version number stays the same.

## Code map

| File | What lives there |
|---|---|
| `main.go` | `App` struct, startup order, all routes, static file serving with cache busting, `healthcheck` and `version` subcommands. |
| `config.go` | `.env` parsing (`Config`, `User`), `MEDIA_ROOTS` normalisation, `USERS` (admins) parsing. |
| `auth.go` | Signed session cookie, `withUser` middleware, `authed` / `admin` / `adminOrKey` / `userOrKey` guards. |
| `users.go` | `UserStore` (`.env` admins + database users), PBKDF2 hashing, in-app password for `.env` admins, Admin → Users API, change password. |
| `db.go` | Schema (`schemaSQL`), `migrate()`, `seedLibraries()`. |
| `library.go` | `LibStore` (libraries cached in memory), `canSee()` visibility rule, library CRUD, folder browser, scan scheduler (per library, and "scan all" kept in `meta` as `scan_all`). |
| `scanner.go` | Scan queue and the four phases, progress/ETA, webhook, `finalizeFolders()` counts and covers, `RefreshFolder()`. |
| `info.go` | `.info` reader (YAML subset) and `FolderInfo`. |
| `edit.go` | Move files between albums, write `.info` from the app, album list for the Move picker. |
| `api.go` | Login, `/me`, `/me/prefs`, libraries, folders, items (filters, paging, A–Z letters), favourites, playlists. |
| `collections.go` | Collections (lists of albums). |
| `media.go` | Media details, originals with range requests, thumbnails (path scheme, Go downscale → WebP via ffmpeg, regeneration). |
| `transcode.go` | ffmpeg argument builder for each `HWACCEL`, with CPU fallback. |
| `hls.go` | HLS sessions: start/stop, pause/resume ffmpeg, segment pruning, idle reaper, `MAX_TRANSCODES` eviction. |
| `trash.go` | Move to `.trash`, restore, delete forever, hourly purge, `moveFile()` across filesystems. |
| `metrics.go` | Response-time ring buffers, System page data, disk speed test. |
| `tasks.go` | Tools task runner: plugin interface, plan → preview → run, undo journal, resume after restart, staleness check, API. |
| `plug_names.go` | Built-in *Name cleaner* (album names, transliteration, flatten, hash/date file names). |
| `plug_optimize.go` | Built-in *Photo optimiser* and *Video optimiser* (photo scaling with EXIF, video re-encode chain, result checks, swap and undo). |
| `plug_move.go` | Built-in *Album mover* (`move_folder` actions): folder moves within or across libraries and disks, keeping ids; undo. |
| `plug_join.go` | Built-in *Video joiner* (`join_videos`): finds split recordings (format, file times, names, frame check), joins them with ffmpeg concat (stream copy), checks the length, swaps in place; undo. |
| `plug_quality.go` | Built-in *Low-quality video finder*: strictness limits, reasons per video (resolution, bits per pixel, blocks, real detail), moves into a new *Low quality* album (`move_media` with `dir`), cached picture checks in `video_checks`. |
| `vquality.go` | Picture measures from grey frames (ffmpeg → PGM): blockiness at 8-px borders, real detail from an FFT of rows and columns. |
| `plug_merge.go` | Built-in *Album merger*: several albums into one (`scope: "albums"`, `params.albums` + `folder_id` = the album to merge into), then optional optimise steps with `_expect_rel` stamps. |
| `plug_external.go` | Discovery of your own plugins in `PLUGINS_DIR` and the JSON stdin/stdout protocol. |
| `plugins/` | Example plugin (*Strip camera prefixes*, Python). Copied into the image at `/plugins`. |
| `web/index.html` | Shell page; loads `i18n.js` then `app.js`. |
| `web/app.js` | The whole single-page app (one IIFE, no framework). |
| `web/i18n.js` | `pt-PT` dictionary keyed by the British English strings. |
| `web/app.css` | Night theme tokens and all styles; phone rules under `@media (max-width: 860px)`. |
| `web/vendor/hls.min.js` | hls.js 1.7.3, loaded only when a transcode starts in a non-Safari browser. |
| `Dockerfile` | `golang:1.24` build stage → Debian runtime with jellyfin-ffmpeg 7 (falls back to Debian ffmpeg). |
| `docker/entrypoint.sh` | Drops to `PUID:PGID` with `setpriv`, adding the groups that own `/dev/dri`. |

## Database schema

**Schema version 2.** `migrate()` runs `schemaSQL` on every start. Every statement is `CREATE … IF NOT EXISTS` or `ALTER … ADD COLUMN IF NOT EXISTS`, so additive changes need no migration step. Bumping `schemaVersion` drops and rebuilds the index tables (`libraries`, `library_paths`, `folders`, `media`, `favorites`, `playlists`, `playlist_items`, `trash`). The index is only a cache of the disk, so a scan refills it. Users, collections and preferences are not dropped. Only bump it when a change can't be made additively.

```mermaid
erDiagram
  libraries ||--o{ library_paths : "has folders"
  libraries ||--o{ folders : contains
  libraries ||--o{ media : contains
  library_paths ||--o{ folders : "path_id (0 = merged root)"
  folders ||--o{ folders : "parent_id"
  folders ||--o{ media : "folder_id"
  folders ||--o{ collection_items : ""
  collections ||--o{ collection_items : ""
  media ||--o{ favorites : ""
  media ||--o{ playlist_items : ""
  playlists ||--o{ playlist_items : ""
  libraries |o--o{ trash : "library_id (SET NULL)"
  libraries ||--o{ tasks : ""
  tasks ||--o{ task_actions : ""
  users ||--o| user_prefs : "lower(name) = user_key"
```

User references (`favorites.user_name`, `playlists.created_by`, `user_prefs.user_key`, `libraries.users[]`) are **names, not foreign keys**, because `.env` administrators have no row in `users`.

### `libraries`
One media library, as set up in Admin → Libraries & scan.

| Column | Type | Notes |
|---|---|---|
| `id` | serial PK | |
| `slug` | text, unique | Used in the scan API (`/scan/{slug}`) and user library access. |
| `name` | text | Display name. |
| `kind` | text | `albums` · `videos` · `photos`. |
| `enabled` | bool | Disabled libraries are hidden and never scanned. |
| `schedule` | text | `off` · `interval` · `daily`. |
| `interval_hours` / `daily_hour` | int | Used by the matching schedule (1–720 h / 0–23). |
| `users` | text[] | Who may see it. Empty = everyone. |
| `last_scan_id` | bigint | Increments each scan; rows not stamped with it are removed as stale. |
| `last_scan_at` / `last_scan_started` | timestamptz | Last finished scan / when it started. |
| `created_at` | timestamptz | |

### `library_paths`
The disk folders that make up a library (several are merged into one).

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | Referenced as `path_id` by `folders` and `media`. |
| `library_id` | → libraries, cascade | |
| `path` | text | Container path, inside `MEDIA_ROOTS`. |
| `position` | int | Order in the editor. |

### `folders`
Every folder (album) seen by a scan, as a tree.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | |
| `library_id` | → libraries, cascade | |
| `path_id` | bigint | Which `library_paths` row. **0 = the merged library root**, shared by all paths. |
| `parent_id` | → folders, cascade | `NULL` only for the root. |
| `rel_path` / `name` | text | Path relative to the library folder / folder name. |
| `sort_name` | text `COLLATE "C"` | Lower-case sort key (byte order: fast and predictable). |
| `title`, `year`, `location`, `tags[]`, `description` | | From `.info`. `title` overrides `name` in the UI. |
| `cover_override` | text | `cover:` from `.info` (a file name). |
| `cover_media_id` | bigint | Chosen cover (random, or the override). |
| `direct_count` / `total_count` | int | Items directly inside / including sub-albums (damaged files excluded). |
| `total_photos` / `total_videos` | int | The two numbers on album covers. |
| `seen_scan` | bigint | Last scan that saw it; older rows are deleted at the end of a scan. |

Unique: `(library_id, path_id, rel_path)`. Index: `folders_parent (parent_id, sort_name)`.

### `media`
One photo or video file.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | Also the thumbnail file name. |
| `library_id` | → libraries, cascade | |
| `path_id` | bigint | The real `library_paths` row (never 0). |
| `folder_id` | → folders, cascade | |
| `rel_path`, `name`, `sort_name` | text | As in `folders`. |
| `kind` | text | `photo` · `video`. |
| `quality` | text | Videos: `4K` · `FHD` · `HD` · `SD` (from height). |
| `width`, `height`, `duration`, `vcodec`, `acodec`, `bitrate` | | From ffprobe (videos) or the image header. |
| `size`, `mtime` | bigint | Unchanged size + mtime = the file is skipped on rescans. |
| `probed` | bool | Videos waiting for ffprobe have `false`. |
| `thumb_state` | smallint | `0` pending · `1` done · `2` failed (damaged file: hidden everywhere). |
| `seen_scan` | bigint | As in `folders`. |

Unique: `(library_id, path_id, rel_path)`. Indexes: `(folder_id, sort_name)`, `(folder_id, kind, quality, sort_name)` and `(library_id, kind, quality, sort_name)` for grid filters; partial indexes for pending probes and pending thumbnails.

### `favorites`
| Column | Type | Notes |
|---|---|---|
| `user_name` | text | PK part. Removed when the user is deleted. |
| `media_id` | → media, cascade | PK part. |
| `created_at` | timestamptz | |

### `playlists` / `playlist_items`
Global lists of photos and videos, shared by everyone.

| Table | Columns |
|---|---|
| `playlists` | `id` bigserial PK · `name` · `created_by` (user name) · `created_at` |
| `playlist_items` | `playlist_id` → playlists (cascade) · `media_id` → media (cascade) · `position` int. PK `(playlist_id, media_id)`, index `(playlist_id, position)`. |

### `collections` / `collection_items`
Global lists of albums.

| Table | Columns |
|---|---|
| `collections` | `id` bigserial PK · `name` · `created_by` · `created_at` |
| `collection_items` | `collection_id` → collections (cascade) · `folder_id` → folders (cascade) · `position` int. PK `(collection_id, folder_id)`, index `(collection_id, position)`. |

### `users`
Accounts created in Admin → Users. `.env` administrators are **not** stored here.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | |
| `name` | text | Unique index on `lower(name)`. |
| `pass_hash` | text | `pbkdf2-sha256$<iterations>$<salt b64>$<key b64>`. |
| `role` | text | `user` · `admin`. |
| `all_libs` / `libs` | bool / text[] | Library access: everything, or these slugs. |
| `disabled` | bool | Disabled accounts can't sign in; their sessions stop working. |
| `created_at` / `last_seen` | timestamptz | `last_seen` is updated at most once a minute. |

### `user_prefs`
| Column | Type | Notes |
|---|---|---|
| `user_key` | text PK | `lower(user name)`; works for `.env` admins too. |
| `lang` | text | `''` = follow the browser · `en-GB` · `pt-PT`. |
| `pin_hash`, `pin_len` | text, int | Privacy PIN (PBKDF2 like passwords); `''` = no PIN. The length only lets the PIN screen check as soon as enough digits are in. |
| `lock_minutes` | int | When to lock: `0` = as soon as you leave, or 1 / 5 / 15 / 60. |
| `updated_at` | timestamptz | |

### `tasks`
One run of a tool on a library or album.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | |
| `plugin` | text | Plugin id, e.g. `name-cleaner`. |
| `library_id` | → libraries, cascade | |
| `folder_id` | → folders, SET NULL | The chosen album; `NULL` = whole library. |
| `params` | jsonb | The settings it was planned with. |
| `auto_run` | bool | Start as soon as the plan is ready, without approval. |
| `state` | text | `planning` → `planned` → `queued` → `running` → `done` · `failed` · `cancelled`; then `undoing` → `undone`. |
| `message` | text | Why it failed, or a note. |
| `total` / `done` / `failed` | int | Counts of actions (done includes skipped). |
| `bytes_before` / `bytes_after` | bigint | Estimates while planned, real numbers after the run. |
| `created_by`, `created_at`, `started_at`, `finished_at` | | |

### `task_actions`
One proposed change of a task, and its undo record.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | |
| `task_id` | → tasks, cascade | Index `(task_id, seq)` and `(task_id, state)`. |
| `seq` | int | Order in the plan. Renames and moves run first, in this order; photos and videos after, one of each at a time. |
| `kind` | text | `rename_media` · `move_media` · `rename_folder` · `trash_media` · `optimize_image` · `reencode_video`. |
| `media_id` / `folder_id` | bigint | What it changes (no foreign key: the row may be gone later). |
| `before` / `after` | text | What the preview shows. |
| `params` | jsonb | What to do (`name`, `folder_id`, `max_px`…) plus the file's `_rel`, `_size`, `_mtime` at planning time, used to skip stale plans. A plugin can set `_expect_rel` for a step that runs after a move in the same task; it becomes `_rel`. |
| `state` | text | `pending` · `excluded` (unticked) · `committing` (swapping files) · `done` · `failed` · `skipped` · `undone`. |
| `error` | text | Why it failed or was skipped. |
| `size_before` / `size_after` | bigint | |
| `undo` | jsonb | What undo needs: old name, folder and path; for replaced files the bin entry (`trash_id`) and the old index values. |
| `done_at` | timestamptz | |

### `trash`
Files and whole albums moved to a library's `.trash` folder.

| Column | Type | Notes |
|---|---|---|
| `id` | bigserial PK | |
| `library_id` / `library_name` | → libraries (SET NULL) / text | The name is kept for display after a library is deleted. |
| `root` | text | The library folder at delete time. |
| `orig_rel_path` | text | Where the file goes back on restore. |
| `trash_token` | text | Random folder: `<root>/.trash/<token>/<orig_rel_path>`. |
| `name`, `kind`, `size` | | For the Bin page. `kind` is `photo`, `video`, or `album` for a whole album folder. |
| `items` | int | Photos and videos inside an album entry. |
| `deleted_by` / `deleted_at` | text / timestamptz | A user name, or `tool: <plugin>` for originals replaced by a tool. Purged after `TRASH_DAYS`. |

### `video_checks`
Picture measures from the Low-quality video finder, reused while the file is unchanged.

| Column | Type | Notes |
|---|---|---|
| `media_id` | → media PK (CASCADE) | |
| `size`, `mtime` | bigint | The file when measured; a changed file is measured again. |
| `version` | int | The measuring method; a new one measures again. |
| `result` | jsonb | `frames`, `w`, `h` (frame as looked at, up to 1920 wide), `real_lines`, `blocks`. |
| `checked_at` | timestamptz | |

### `meta`
| Key | Value |
|---|---|
| `schema_version` | `2` |
| `envpw:<lower name>` | In-app password of a `.env` admin: `<container id>\|<.env fingerprint>\|<pbkdf2 hash>`. Ignored and deleted when the container id or the `.env` password changes. |

## How things work

### Sign-in and sessions

- The cookie `phos_session` holds `base64(name|expiry|sessionVersion).HMAC-SHA256`, valid for 30 days.
- `sessionVersion` is a short hash of the user's password (or hash). Changing a password therefore invalidates every other session without a sessions table. `reissueIfSelf` gives the current device a fresh cookie.
- `withUser` resolves the cookie on every request. `UserStore.Get` returns `nil` for disabled users, so they're signed out straight away.
- The scan endpoints also accept `X-Api-Key` (or `?api_key=`) for Home Assistant.
- Library visibility is decided in `canSee(u, lib)`: admins see everything; otherwise the library must be enabled, its `users` list must be empty or contain the user, and the user must have `all_libs` or the slug in `libs`.

### Scanning

The queue runs **one scan at a time**. Each scan stamps `seen_scan` with a new `last_scan_id`. The overall percentage is weighted per phase:

| # | Phase | Weight | Work |
|---|---|---|---|
| 1 | Discover files | 5% | Walk the folders, read `.info` skip rules, count files. |
| 2 | Read folders & .info | 25% | Upsert `folders` and `media`. Size and mtime unchanged = skipped. Album counts are finalised right after, so albums appear early. |
| 3 | Probe videos | 20% | ffprobe for videos with `probed = false` (`PROBE_WORKERS` in parallel). |
| 4 | Thumbnails | 50% | Rows with `thumb_state = 0` (`THUMB_WORKERS` in parallel). |

At the end, rows with an old `seen_scan` are deleted and `finalizeFolders()` recomputes counts and covers.

**Time left** = average seconds of the last 5 one-percent steps × the percent remaining. Progress goes to the UI (`/scan/status`, polled every 2–5 s) and to the webhook every 1%.

**Safety abort:** if a library folder is missing, or empty while it had items, the scan stops before deleting anything.

### Thumbnails

- Stored at `data/thumbs/<id % 256 as 2 hex digits>/<media id>.webp`, so there are 256 sub-folders and no huge directory.
- Photos are decoded in Go, box-filter downscaled to `THUMB_SIZE`, EXIF-rotated, then piped as raw RGBA into ffmpeg's `libwebp` (JPEG fallback if WebP isn't available). Videos use an ffmpeg frame.
- `findThumb` accepts any extension, so changing `THUMB_FORMAT` keeps old thumbnails until a rebuild. A missing thumbnail is regenerated on request.
- The URL carries `thumb_rev` (format, size and quality), so browsers refetch after a rebuild. Responses are cached for a week.

### Streaming (HLS)

1. The player opens `/media/{id}/hls/{sid}/index.m3u8?q=3m&t=<start>` with a random `sid` per playback.
2. `hls.go` starts ffmpeg (`transcode.go` builds the arguments for QSV, VA-API, V4L2 or CPU) writing 4-second segments into `TRANSCODE_DIR/<sid>/`.
3. Segment requests update the player position. ffmpeg is paused with `SIGSTOP` more than 60 segments ahead and resumed below 30. Segments more than 30 behind are deleted; a request for a deleted segment gets `410` and the player restarts there.
4. A session ends on `DELETE /hls/{sid}` (viewer closed), after 5 minutes idle, or when `MAX_TRANSCODES` needs the slot (oldest first).

Direct play uses `/stream`, with range requests on the original file.

### Tools tasks

- **Planning** runs the plugin in the background and stores its actions. Each action is stamped with the file's path, size and date at that moment.
- **Run** picks queued tasks one at a time.
  - It waits while the library is being scanned; the scanner in turn waits while a task changes a library (`Scanner.waitFor`).
  - It applies renames and moves first, then photos and videos in two lanes.
  - An action whose file changed since planning is **skipped** ("changed since the plan").
- **Replacing a file** (photo or video) is crash-safe:
  1. Write `.phos-<id>.tmp` next to the original. The dot keeps the scanner away from it.
  2. Check the result.
  3. Mark the action `committing` and record what undo needs.
  4. Move the original to the bin.
  5. Rename the temporary file to the final name.
  6. Update the media row in place: same id, new size/mtime/codec, `thumb_state=0`.

  After a crash, `resumeCommit` finishes or rolls back an action left in `committing`.
- **Undo** walks the done actions backwards:
  - Renames and moves go back. Missing album rows are recreated with `ensureFolderRow` after a merge removed them.
  - Replaced originals come back from the bin and the old index values are restored.
- **Restarts:** `running` tasks become `queued` again, and `planning` tasks are marked failed ("start it again").

### Bin and moves

- Delete moves files with `os.Rename`, falling back to copy + delete across disks (`moveFile`).
- Move to album renames on disk and updates the row. Moving into a merged library root keeps the file on its own disk.

## Frontend

- `web/app.js` is one IIFE with no framework or build. Views are functions that write `innerHTML` into `#content`.
- **Router:** hash based (`#/lib/3`, `#/folder/42?filter=video&page=2`). `go(hash)` adds a history step; `nav(hash)` replaces the current one (filters, sort, paging), so Back leaves the album.
- **State** lives in the `S` object: current user, libraries, selection sets (`S.sel` items, `S.asel` albums), the viewer and the scan status.
- **Scroll restore:** the scroll position is saved into `history.state` and restored on Back.
- **Long press:** touch events with a 450 ms timer; the context menu event does the same on desktop.
- **Per-device settings** (quality, page size, fit mode, A–Z letter) go through `pref()` / `setPref()` in `localStorage` with the `phos.` prefix; old `atrium.` keys are still read.
- **User settings** that should follow the user (language) go to the server: `PUT /api/v1/me/prefs`.
- **Escaping:** every value from the server or the disk goes through `esc()` before it reaches `innerHTML`.
- **Theme:** colours are CSS tokens on `:root` in `app.css` (`--bg`, `--surface`, `--text`, `--muted`, `--accent` …). Use the tokens; don't add literal colours.
- **Nothing from other sites.** Fonts (Sora, Manrope, JetBrains Mono, variable, Latin + Latin Extended, in `web/fonts/`) and hls.js (`web/vendor/`) are served by Phos itself, so the app makes no requests to Google or any CDN and works offline on the LAN.
- **Content Security Policy:** every response carries a strict CSP (`main.go`, `contentSecurityPolicy`): scripts only from Phos, no inline scripts or `eval`, `blob:` only for HLS playback and images, and no framing by other sites. Inline `<script>`, `onclick=` attributes and third-party URLs will be blocked: keep code in `app.js` and assets in `web/`. Inline `style=` attributes are allowed.

## Translations

- Every visible string in `app.js` is written in **British English** and wrapped:
  - `t('Text')` or `t('Hello {name}', { name })` for normal strings.
  - `tn(n, '1 album', '{n} albums')` for plurals; `{n}` is formatted for the current language.
- `web/i18n.js` maps those exact English strings to `pt-PT`. Unknown strings fall back to English, so a missing translation never breaks anything.
- Server error messages are passed through `t()` in `api()`, so add them to `i18n.js` too.
- Placeholders are replaced raw: **escape user data first** (`t('Edit {name}', { name: esc(name) })`), except where the result goes through `esc()` anyway (`confirmBox` titles, `toast`).
- **To add a language:** add it to `LANGS` and `detectLang()` in `app.js`, to `uiLangs` in `api.go`, and add a block to `i18n.js`.
- **Coverage check:** grep every `t(` / `tn(` literal and compare it with the dictionary keys. A missing key shows up in English in the UI.

## Writing a plugin

A plugin is a folder in `PLUGINS_DIR` with a `plugin.json` and any program. It **only proposes** changes: Phos previews and applies them, with undo.

```json
{
  "id": "strip-prefixes",
  "name": "Strip camera prefixes",
  "version": "1.0",
  "description": "IMG_1234.jpg → 1234.jpg",
  "run": ["python3", "plugin.py"],
  "timeout_minutes": 10,
  "params": [
    { "key": "prefixes", "label": "Prefixes", "type": "text", "default": "IMG_, DSC_", "help": "Comma separated" }
  ]
}
```

- **`id`**: 2–49 lower-case letters, digits, `.`, `-` or `_`.
- **`params`**: types are `bool`, `text`, `int` and `select` (with `"options": [...]`). The Tools form is built from them.
- **Running:** `run` executes in the plugin folder, as the Phos user, with `PHOS_PLUGIN_DIR` set. The image includes `python3`, and Phos waits up to `timeout_minutes` (default 30).

**Request on stdin:**

```json
{ "params": { "prefixes": "IMG_, DSC_" },
  "library": { "id": 8, "name": "Family", "kind": "albums" },
  "album": "2019/Algarve",
  "files": [ { "id": 392, "name": "IMG_1234.jpg", "path": "/media/family/2019/Algarve/IMG_1234.jpg",
               "rel": "2019/Algarve/IMG_1234.jpg", "album": "2019/Algarve", "kind": "photo",
               "size": 385488, "mtime": 1563125525, "width": 0, "height": 0, "duration": 0, "vcodec": "" } ] }
```

**Answer on stdout:**

```json
{ "actions": [ { "kind": "rename", "id": 392, "name": "1234.jpg" },
               { "kind": "trash",  "id": 401, "reason": "blurry" } ] }
```

- **`rename`** keeps the file in its folder. The new name must keep the media type (photo stays photo). Clashes get `-1`, `-2`.
- **`trash`** moves the file to the Bin.
- **Anything else is ignored:** unknown kinds, ids outside the request, and duplicates.
- **Built-in tools** implement the Go `Plugin` interface (`Info()` and `Plan()`). A new built-in goes into `newTaskRunner`, and new action kinds need an executor in `tasks.go` / `plug_optimize.go`.

## Local development

```bash
# PostgreSQL
docker run -d --name phos-pg -e POSTGRES_USER=phos -e POSTGRES_PASSWORD=phos -e POSTGRES_DB=phos -p 5432:5432 postgres:16-alpine

# Phos (needs ffmpeg/ffprobe on the PATH; GOPROXY=direct if the proxy is blocked)
export DATABASE_URL='postgres://phos:phos@localhost:5432/phos?sslmode=disable'
export USERS='me:devpass' MEDIA_ROOTS="$HOME/Pictures" DATA_DIR=./devdata LISTEN=:8080 HWACCEL=none
go run .
```

- Web files are **embedded**: rebuild (`go run .` again) after changing anything in `web/`.
- `go run . version` prints the version; `go run . healthcheck` is what Docker runs.
- Before a release: `gofmt -l .` (must print nothing), `go vet ./...`, then click through an **Albums** library, a **Videos** library, the viewer and Admin on desktop and phone width, in both languages.

## Conventions

- **Dependencies:** the only Go dependency is `github.com/lib/pq`. Prefer the standard library.
- **Version:** bump `version` in `main.go` for every release. It also busts browser caches.
- **Schema changes:** additive `ADD COLUMN IF NOT EXISTS` / `CREATE … IF NOT EXISTS` in `schemaSQL`. Bump `schemaVersion` only when the index must be rebuilt.
- **Disk safety:** never delete media directly; go through the bin. Library delete only touches the database and thumbnails.
- **Errors:** handlers return `{ "error": "short lower-case message" }` via `jsonErr`. Add the message to `i18n.js`.
- **Copy:** short, plain, British English in the source, and the user's words (a person picks *albums*, not *folders rows*).

## API reference

Everything the web app does goes through this JSON API, so anything you can do in the app you can script too. The base path is `/api/v1`; the examples use `http://phos.lan:8080`.

### Conventions

- **Requests and answers are JSON** (`Content-Type: application/json`), except files: thumbnails, originals, streams and HLS segments.
- **Errors** come as `{"error": "message"}` with a status code:

  | Code | Meaning |
  |---|---|
  | 400 | Bad request: missing or wrong fields (the message says which). |
  | 401 | `login required` (or `login or X-Api-Key required`), or a wrong password at sign-in. |
  | 403 | `admin only`, a wrong current password, or a wrong PIN. |
  | 404 | Not found, or not in a library this user can see. |
  | 409 | The thing is busy or in the wrong state (e.g. a task that isn't planned yet). |
  | 423 | `locked`: the privacy PIN is on and this session hasn't been unlocked. See [Privacy PIN](#privacy-pin). |
  | 429 | Too many wrong PINs; wait the number of seconds in the message. |
  | 503 | `/healthz` only: the database is down. |

- **Ids** are numbers (`media`, `folders`, `libraries`, `tasks`…). Libraries also have a `slug` (used by scans and `.env`).
- **Lists of ids** are sent as `{"ids": [1, 2, 3]}`.
- **Pages** take `page` (from 1) and `size`; answers carry `total`, `page` and `size`.

### Authentication

| Who | How | Used by |
|---|---|---|
| **session** | Cookie `phos_session` (HttpOnly, signed, 30 days), set by `POST /api/v1/login`. | The web app and scripts. |
| **admin** | A session of a user with the administrator role. | Admin pages, tools, deleting and moving files. |
| **key** | Header `X-Api-Key: <API_KEY from .env>`. | Home Assistant and other automations: scans, and thumbnails/streams for media players. Empty `API_KEY` turns key access off. |

Sign in with curl and keep the cookie:

```bash
curl -c phos.cookies -H 'Content-Type: application/json' \
     -d '{"username":"luis","password":"…"}' http://phos.lan:8080/api/v1/login
curl -b phos.cookies http://phos.lan:8080/api/v1/libraries
```

Every user sees only their libraries (Admin → Users); asking for an album, item or file outside them is refused (403 or 404).

#### Privacy PIN

When a user turns on a PIN (avatar menu → Privacy PIN), every request also needs the unlock cookie `phos_unlock`. Without it the API answers **423** except for `/me`, `/me/unlock`, `/me/lock`, `/login` and `/logout`. `POST /me/unlock` with the PIN sets the cookie; it slides forward while the app is used and expires after the chosen time away (`lock_minutes`; with 0, after 2 minutes without requests). Signing in with the password also unlocks. After 5 wrong PINs there is a 30-second wait, after 10 the session is signed out.

---

### Server

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/healthz` | — | Health check for Docker. |

```json
{"rev":"0.12.0-dev-9222a1cf","status":"ok","version":"0.12.0-dev"}
```

`rev` is the build stamp: the version plus a hash of the web files. It changes whenever the app changes, even with the same version number. A failed database ping answers 503 with `"status": "db down"`.

### Account

| Method | Path | Auth | Body → answer |
|---|---|---|---|
| POST | `/api/v1/login` | — | `{username, password}` → the same as `/me`, and sets the session cookie. 401 on a wrong password (after a short delay). |
| POST | `/api/v1/logout` | — | Clears the session and unlock cookies. |
| GET | `/api/v1/me` | session | Who is signed in (below). Answers even while locked, with `"locked": true`. |
| PUT | `/api/v1/me/prefs` | session | `{lang: "" \| "en-GB" \| "pt-PT"}`. Empty follows the browser. |
| POST | `/api/v1/me/password` | session | `{current, new}`. Signs out your other devices. |
| PUT | `/api/v1/me/pin` | session | `{password, pin?, lock_minutes?, remove?}`. Set or change the PIN (4–8 digits), the time away before it locks (`0, 1, 5, 15, 60`; 0 = as soon as you leave the app), or remove it. The password is always needed, except to change only `lock_minutes`. |
| POST | `/api/v1/me/unlock` | session | `{pin}` → `/me`, and sets the unlock cookie. 403 wrong PIN, 429 wait, 401 after 10 tries. |
| POST | `/api/v1/me/lock` | session | Locks now (the app calls it when you leave, with "as soon as you leave"). |

```json
{"admin":true,"hwaccel":"none","lang":"","lock_minutes":5,"name":"luis","pin":false,"pin_len":0,
 "rev":"0.12.0-dev-9222a1cf","source":"env","thumb_rev":"webp400-72","trash_days":30,"version":"0.12.0-dev"}
```

`source` is `env` for administrators from `.env` and `db` for users made in the app; `thumb_rev` changes when the thumbnail settings change, so the app can bust its cache.

### Browsing

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/v1/libraries` | session | The libraries this user can see. |
| GET | `/api/v1/folders/{id}` | session | An album: breadcrumbs, `.info` fields and sub-albums. |
| GET | `/api/v1/libraries/{id}/folders` | session | Every album of a library with its path and count (the Move picker). |
| POST | `/api/v1/folders/{id}/shuffle-cover` | session | Picks a new random cover → `{cover_id}`. |
| PUT | `/api/v1/folders/{id}/info` | admin | `{title, year, location, tags[], description}`, written to the album's `.info` file. |
| GET | `/api/v1/items` | session | The grid: photos and videos of an album, library, favourites or playlist (below). |
| GET | `/api/v1/letters` | session | A–Z jump offsets for the same scope and filters as `/items`. |
| GET | `/api/v1/media/{id}` | session | One file's details. |

`GET /api/v1/libraries`

```json
[{"id":1,"slug":"family","name":"Family Albums","kind":"albums","root_folder_id":1,"count":66,"photos":66,"videos":0,
  "cover_id":23,"last_scan_at":"2026-12-09T22:34:33.8957Z"}]
```

`kind` is `albums`, `videos` or `photos`.

`GET /api/v1/folders/2`

```json
{"id":2,"name":"Algarve Summer 2024","folder_name":"Algarve Summer 2024","is_root":false,
 "library":{"id":1,"kind":"albums","name":"Family Albums","slug":"family"},
 "breadcrumbs":[{"id":1,"name":"Family Albums"},{"id":2,"name":"Algarve Summer 2024"}],
 "count":12,"direct_count":12,"cover_id":8,"children":[],
 "has_info":true,"title":"Algarve Summer 2024","year":2024,"location":"Lagos, Portugal",
 "tags":["beach","family"],"description":"Two weeks by the sea."}
```

`children` holds the sub-albums in the same shape as library cards (`id`, `name`, `count`, `photos`, `videos`, `cover_id`, `year`). `count` includes sub-albums; `direct_count` is only the album's own files.

#### `GET /api/v1/items`

Exactly one scope:

| Scope | |
|---|---|
| `folder={id}` | One album (its own files). |
| `library={id}` | A whole library (Videos and Photos views). |
| `favorites=1` | This user's favourites. |
| `playlist={id}` | A playlist, in its order. |

Options:

| Parameter | Values | |
|---|---|---|
| `filter` | `all` (default) · `photo` · `video` · `4K` · `FHD` · `HD` · `SD` | Type or video quality, by the picture's shorter side: 4K ≥ 2000 px, FHD ≥ 1000, HD ≥ 700, SD below. |
| `len` | `lt1` · `1-3` · `3-5` · `gt5` | Only videos of that length: under 1 minute, 1 up to 3, 3 up to 5, 5 minutes and longer. |
| `sort` | `asc` (default) · `desc` · `dur` · `dur_asc` | Name A–Z / Z–A, longest first / shortest first (photos last). |
| `page`, `size` | from 1 · 1–1000 (default 100) | |

```json
{"items":[{"id":72,"kind":"video","name":"Boat trip.mp4","folder_id":13,"width":854,"height":480,
           "duration":333,"quality":"SD","fav":false,"thumb":true,"v":1796855620}],
 "total":8,"page":1,"size":1,
 "counts":{"all":8,"photo":0,"video":8,"4K":0,"FHD":0,"HD":0,"SD":8},
 "dur_counts":{"lt1":3,"1-3":3,"3-5":1,"gt5":1}}
```

`counts` are for the scope without a filter (for the filter chips); `dur_counts` are how many videos (with the current filter) fall in each length band. `v` changes when the file changes: put it on thumbnail URLs (`/thumb?v=…`) so browsers cache them safely. `thumb: false` means the thumbnail isn't made yet.

`GET /api/v1/letters?library=1` (also `folder=`, `filter=`, `sort=`) → `[{"letter":"A","count":12,"offset":0}, …]`, one entry per letter (`#` for digits and others), where `offset` is the item's position in the sorted list. Only for name sorting.

`GET /api/v1/media/1`

```json
{"id":1,"kind":"photo","name":"IMG_2001.jpg","path":"/family/Algarve Summer 2024","folder_id":2,
 "library":{"id":1,"kind":"albums","name":"Family Albums","slug":"family"},
 "folder":{"title":"Algarve Summer 2024","year":2024,"location":"Lagos, Portugal","tags":["beach","family"],"name":"Algarve Summer 2024"},
 "size":140840,"width":0,"height":0,"duration":0,"quality":"","vcodec":"","acodec":"","bitrate":0,
 "direct_playable":false,"fav":true,"v":1796855546}
```

For videos, `direct_playable` says whether browsers can play the file as it is (H.264/AAC in MP4, for example); otherwise use HLS.

### Files and streaming

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/v1/media/{id}/thumb` | session or key | The thumbnail (WebP or JPEG, longest side `THUMB_SIZE`). Made on the fly if missing. |
| GET | `/api/v1/media/{id}/original` | session or key | The original file. `?download=1` sends it as an attachment. |
| GET | `/api/v1/media/{id}/stream` | session or key | The original video for direct play, with HTTP range requests (seeking). |
| GET | `/api/v1/media/{id}/hls/{sid}/index.m3u8?q=3m&t=0` | session or key | Starts (or joins) a transcode and returns the HLS playlist. |
| GET | `/api/v1/media/{id}/hls/{sid}/{segment}` | session or key | The playlist's segments. |
| DELETE | `/api/v1/hls/{sid}` | session or key | Stops a transcode (the app does this when the player closes). |

HLS: pick any `sid` (a random string per playback). `q` is `3m` (720p, 3 Mbps) or `1m5` (480p, 1.5 Mbps); `t` starts at that second. Each session can run ahead of playback by about 4 minutes, then ffmpeg pauses; at most `MAX_TRANSCODES` run at once, and idle sessions are stopped.

```bash
# A video in VLC or mpv, through HLS, with the API key
mpv "http://phos.lan:8080/api/v1/media/72/hls/mpv1/index.m3u8?q=3m" --http-header-fields="X-Api-Key: $KEY"
```

### Favourites, playlists and collections

Favourites are per user. Playlists (of photos and videos) and collections (of albums) are shared by everyone who can see the files.

| Method | Path | Auth | Body → answer |
|---|---|---|---|
| POST | `/api/v1/favorites` | session | `{ids, on}` → `{ok}` |
| GET | `/api/v1/playlists` | session | `[{id, name, count, cover_id, created_by}]` |
| POST | `/api/v1/playlists` | session | `{name, ids?}` → `{id}` |
| GET | `/api/v1/playlists/{id}` | session | `{id, name, created_by}`; its items come from `/items?playlist={id}`. |
| PATCH | `/api/v1/playlists/{id}` | session | `{name}` renames. |
| DELETE | `/api/v1/playlists/{id}` | session | Deletes the list (not the files). |
| POST | `/api/v1/playlists/{id}/items` | session | `{ids, remove?}` adds (at the end) or removes. |
| GET | `/api/v1/collections` | session | `[{id, name, count, cover_id, created_by}]` |
| POST | `/api/v1/collections` | session | `{name, ids?}` (album ids) → `{id}` |
| GET | `/api/v1/collections/{id}` | session | `{id, name, created_by, albums: [{id, name, library, count, photos, videos, cover_id, year}]}` |
| PATCH | `/api/v1/collections/{id}` | session | `{name}` |
| DELETE | `/api/v1/collections/{id}` | session | |
| POST | `/api/v1/collections/{id}/folders` | session | `{ids, remove?}` |

### Changing files

These change files on disk, so they are for administrators.

| Method | Path | Auth | Body |
|---|---|---|---|
| POST | `/api/v1/media/delete` | admin | `{ids}`: photos and videos to the Bin. |
| POST | `/api/v1/media/move` | admin | `{ids, folder_id}`: into another album, also in another library (`folder_id` may be a library's root folder). A file whose name is already there is left where it is and reported in the answer. |
| POST | `/api/v1/folders/delete` | admin | `{ids}`: whole albums, with their sub-albums, to the Bin (one Bin entry each). |

Moving **albums** is done by the *Album mover* tool (a task with Undo): `POST /api/v1/admin/tasks` with `{"plugin":"album-move","library_id":…,"params":{"albums":[…],"dest_folder":<folder id>}}`.

### Bin

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/v1/trash` | admin | `[{id, name, kind, library, path, size, items, deleted_by, deleted_at, days_left, thumb}]`. `kind` is `photo`, `video` or `album`. |
| GET | `/api/v1/trash/{id}/thumb` | admin | Thumbnail of a binned file. |
| POST | `/api/v1/trash/restore` | admin | `{ids}`: back to where they were . |
| POST | `/api/v1/trash/empty` | admin | `{ids}` or `{all: true}`: deleted for good. |

Files in the Bin are removed for good after `TRASH_DAYS`.

### Scans

| Method | Path | Auth | |
|---|---|---|---|
| GET | `/api/v1/scan/status` | session or key | Progress of the running scan (below). |
| POST | `/api/v1/scan/{slug}` | admin or key | Queues a scan of one library; `all` queues every enabled library. → the status. |
| POST | `/api/v1/scan/cancel` | admin or key | Stops the running scan and empties the queue. |

```json
{"state":"scanning","library":"videos","library_name":"Home Videos","phase":"probe","phase_label":"Probe videos",
 "phase_index":2,"percent":62.4,"files_done":30086,"files_total":48215,"eta_seconds":842,
 "started_at":"2026-12-09T22:34:33Z","finished_at":null,"new":120,"changed":3,"removed":0,
 "queue":["family"],"last_steps":[{"at":"…","percent":62,"seconds":13.1}]}
```

`state` is `idle`, `scanning`, `finished`, `failed` or `cancelled`. Phases: `discover` → `index` → `probe` → `thumbs`. `eta_seconds` is the average of the last five 1 % steps × the percent left (can be `null` early on). The same object is sent to `HA_WEBHOOK_URL`, see [Home Assistant](#home-assistant).

### Administration

| Method | Path | Auth | Body → answer |
|---|---|---|---|
| GET | `/api/v1/admin/libraries` | admin | `{libraries: [...], media_roots, users, scan_all}` (`scan_all`: the all-libraries schedule with `last_at` and `next_at`); each library with `paths: [{id, path, ok}]`, `enabled`, `schedule`, `interval_hours`, `daily_hour`, `users`. |
| POST | `/api/v1/admin/libraries` | admin | `{name, kind, paths[], enabled, schedule, interval_hours, daily_hour, users[]}` → the library; the first scan starts. `kind`: `albums` · `videos` · `photos`. `schedule`: `off` · `interval` · `daily`. `users` empty = everyone. |
| PUT | `/api/v1/admin/libraries/{id}` | admin | Same body. |
| PUT | `/api/v1/admin/scan-schedule` | admin | `{schedule, interval_hours, daily_hour}`: scan all enabled libraries on a schedule → the new `scan_all`. |
| DELETE | `/api/v1/admin/libraries/{id}` | admin | Removes the library from Phos; **files on disk are not touched**. |
| GET | `/api/v1/admin/browse?path=/media` | admin | `{path, parent, dirs: [{name, path}]}`: the folder picker, limited to `MEDIA_ROOTS`. |
| GET | `/api/v1/admin/users` | admin | `{users: [{name, admin, all_libs, libs, disabled, source, pw_changed}], libraries}` |
| POST | `/api/v1/admin/users` | admin | `{name, password, admin, all_libs, libs[], disabled}`. Names: 2–32 letters, numbers, `.`, `-`, `_`. |
| PUT | `/api/v1/admin/users/{name}` | admin | Same fields; empty `password` keeps it. For `.env` administrators only `password` can change. |
| DELETE | `/api/v1/admin/users/{name}` | admin | Not for `.env` administrators. |
| GET | `/api/v1/admin/system` | admin | The System page: `server` (memory, load, CPUs, transcodes), `database` (size, cache hit, connections, tables), `requests` (response times), `thumbnails`, `index`, `disks`, `uptime_s`, `version`. |
| POST | `/api/v1/admin/disktest` | admin | Measures read speed of each media disk (a few seconds). |
| POST | `/api/v1/admin/rebuild-thumbs` | admin | Deletes all thumbnails and makes them again (after changing `THUMB_*`). |

### Tools and tasks

A **task** is one run of a tool on a library or an album: Phos makes a **plan** (a list of actions), you look at it, untick what you don't want, then **run** it. Every action can be **undone**. See [Tools](#tools) for what each tool does and [Writing a plugin](#writing-a-plugin) to add your own.

| Method | Path | Auth | Body → answer |
|---|---|---|---|
| GET | `/api/v1/admin/plugins` | admin | `{plugins: [{id, name, description, version, source, scope, params: [{key, label, help, type, default, options}]}], plugins_dir}`. `?reload=1` reads `/plugins` again. |
| GET | `/api/v1/admin/tasks` | admin | The last 100 tasks. |
| POST | `/api/v1/admin/tasks` | admin | `{plugin, library_id, folder_id?, params, auto_run?}` → `{id}`. Settings left out of `params` get the tool's defaults. Planning starts at once; with `auto_run` it runs as soon as the plan is ready. To run on a selection instead of the library or an album, add `scope_albums` (album ids, with their sub-albums) and/or `scope_items` (media ids) to `params`. |
| GET | `/api/v1/admin/tasks/{id}` | admin | `{task, actions, counts, count, page, size}`; actions 200 per page (`?page=`, `?state=`). |
| POST | `/api/v1/admin/tasks/{id}/actions` | admin | `{ids \| all: true, include}`: ticks (`true`) or unticks actions of a planned task. |
| POST | `/api/v1/admin/tasks/{id}/run` | admin | Runs the ticked actions. |
| POST | `/api/v1/admin/tasks/{id}/cancel` | admin | Stops planning or running (what's done stays done, and can be undone). |
| POST | `/api/v1/admin/tasks/{id}/undo` | admin | Undoes every done action, newest first. |
| DELETE | `/api/v1/admin/tasks/{id}` | admin | Removes the record (not the changes). |
| GET | `/api/v1/admin/tasks/{id}/actions/{aid}/preview` | admin | Plays a result that waits for review (Video joiner), with ranges. |
| GET | `/api/v1/admin/tasks/{id}/actions/{aid}/hls/{sid}/{file}` | admin | The same as HLS, for browsers that can't play it directly. |
| POST | `/api/v1/admin/tasks/{id}/actions/{aid}/approve` · `/reject` | admin | Decides one result waiting for review; `aid` = `0` decides all of them. |

Task states: `planning` → `planned` (waits for you) → `queued` → `running` → `done`, `review` (results wait for approval), `failed` or `cancelled`; Undo goes `undoing` → `undone`. Action states: `pending`, `excluded` (unticked), `committing`, `done`, `review`, `rejected`, `skipped` (the file changed since the plan), `failed`, `undone`.

Built-in tools (`plugin` ids): `name-cleaner`, `album-merge`, `album-move`, `video-join`, `photo-optimizer`, `video-optimizer`, `video-quality`. Their `params` are listed by `/admin/plugins`.

```bash
# Find low-quality videos in library 2, strictly, and look at the plan
curl -b phos.cookies -H 'Content-Type: application/json' \
     -d '{"plugin":"video-quality","library_id":2,"params":{"strictness":"strict"}}' \
     http://phos.lan:8080/api/v1/admin/tasks                    # → {"id":7}
curl -b phos.cookies http://phos.lan:8080/api/v1/admin/tasks/7
```

```json
{"task":{"id":7,"plugin":"video-quality","plugin_name":"Low-quality video finder","library_id":2,"library":"Home Videos",
         "folder_id":0,"folder":"","state":"planned","total":8,"done":0,"failed":0,
         "bytes_before":13595270,"bytes_after":13595270,"params":{"strictness":"strict"},"auto_run":false,
         "created_by":"luis","created_at":"2026-12-09T22:34:50Z","message":""},
 "actions":[{"id":1,"kind":"move_media","media_id":67,"before":"2024/Autumn leaves.mp4",
             "after":"2024/Low quality/Autumn leaves.mp4","state":"pending","error":"",
             "size_before":2439595,"size_after":2439595,"duration":0,
             "why":["lowres"],"facts":{"w":854,"h":480,"mbps":0.1,"blocks":1.04,"detail":480}}],
 "counts":{"pending":8},"count":8,"page":1,"size":200}
```

```bash
curl -b phos.cookies -X POST http://phos.lan:8080/api/v1/admin/tasks/7/run
curl -b phos.cookies -X POST http://phos.lan:8080/api/v1/admin/tasks/7/undo   # changed your mind
```

### Webhook

With `HA_WEBHOOK_URL` set, Phos POSTs `{"event": "...", "status": {...}}` (the scan status above) for `scan.started`, `scan.progress` (every 1 %), `scan.finished`, `scan.failed` and `scan.cancelled`.

## Repository layout

```
phos/
├── *.go                  server (package main), see Code map
├── web/                  embedded web app: index.html, app.js, i18n.js, app.css, icons, fonts/, vendor/
├── plugins/              example Tools plugin (Python), copied to /plugins in the image
├── docker/entrypoint.sh  drops to PUID:PGID
├── docs/                 identity artwork and README screenshots
├── Dockerfile, docker-compose.yml, .env.example
├── .github/              CI (gofmt, vet, tests, build, JS syntax, Docker build), issue and PR templates
├── README.md, CHANGELOG.md, CONTRIBUTING.md, SECURITY.md, LICENSE
└── .gitignore, .gitattributes, .editorconfig, .dockerignore
```

Never commit `.env`, `data/` or `pgdata/`; `.gitignore` already excludes them. The Go module is named `phos`; nothing imports it by path.

## Limits

- **Formats:** JPEG, PNG, GIF, WebP, BMP; MP4, MOV, MKV, AVI, WebM, MTS/M2TS, 3GP, WMV, MPG, FLV. No HEIC or RAW yet.
- **One scan at a time.** Others wait in the queue.
- **Tools:** no GPU tone-mapping yet (HDR goes through the CPU), and no OCR/text sorting or RAW handling like the normalizer has.
- **Planned:** Movies and TV Shows libraries reading Jellyfin's `.nfo` files, resume and watched state, subtitles (design written, not built yet).

## Contributing

Bug reports, ideas and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Please report security problems privately, as described in [SECURITY.md](SECURITY.md).

## Licence

Phos is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, change and share it; if you run a changed version for other people over a network, you must offer them its source code too.

hls.js (`web/vendor/hls.min.js`) is © its authors under the Apache License 2.0 ([`web/vendor/hls.js.LICENSE.txt`](web/vendor/hls.js.LICENSE.txt)). The Sora, Manrope and JetBrains Mono fonts (`web/fonts/`) are under the SIL Open Font License 1.1 ([`web/fonts/OFL.txt`](web/fonts/OFL.txt)). The φ icon and the "phos." wordmark are part of this project.

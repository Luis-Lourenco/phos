<p align="center">
  <img src="docs/identity.webp" width="900" alt="Phos">
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-AGPL--3.0-F5B547" alt="Licence: AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/status-beta-F5B547" alt="Status: beta">
</p>

---

**Phos** is a self-hosted media server for your photos and videos. Point it at a folder, and it gives every device on your network a fast grid, full-screen viewer and on-the-fly video streaming — no cloud, no account, just your files.

## Screenshots

| Library | Album | Viewer |
|---|---|---|
| <img src="docs/screenshots/library.webp"> | <img src="docs/screenshots/album.webp"> | <img src="docs/screenshots/viewer.webp"> |

<p align="center">
  <img src="docs/screenshots/phone.webp" width="600" alt="Phos on a phone">
</p>

## Features

- **Your folders, as they are** — no import, no copy; albums follow your folder tree
- **Fast on big collections** — WebP thumbnails, PostgreSQL index; 320,000 files rescan in under 2 minutes
- **Watch anywhere** — direct play when the browser can, otherwise HLS streaming with hardware acceleration (Intel QuickSync, VA-API, Raspberry Pi)
- **Phone-friendly** — swipe viewer, double-tap zoom, long-press to select, sound remembered
- **Multi-user** — per-library access control, privacy PIN, Bin with restore
- **Favourites, playlists and collections** — shared lists of albums, photos and videos
- **Filters** — by type (Photos / Videos), quality (4K / Full HD / HD / SD) and video length (≤ 1 / 3 / 5 min)

## Built-in tools

All tools show a preview before changing anything, and support Undo.

| Tool | What it does |
|---|---|
| **Name cleaner** | Cleans up file and folder names — removes camera prefixes, fixes casing, trims separators |
| **Album merger** | Merges two or more albums into one, with an optional new name |
| **Photo optimiser** | Shrinks large JPEGs to a target size (default ≤ 300 KB) without visible quality loss |
| **Video optimiser** | Re-encodes videos above a bitrate ceiling (default 15 Mbps) using hardware acceleration |
| **Video joiner** | Joins split recordings (e.g. GoPro chapters) into a single file |
| **Low-quality video finder** | Finds blocky, blurry, low-resolution or oversized videos and moves them to a *Low quality* album |

## Plugins

Phos supports external plugins in any language. A plugin is a folder with a `plugin.json` and a script; Phos calls it, gets back a list of actions (rename, move…), shows a preview and applies them with Undo.

Included example plugin:

| Plugin | What it does |
|---|---|
| **Strip camera prefixes** | Removes prefixes like `IMG_`, `DSC_`, `PXL_` from file names |

Drop your own plugin folder into `plugins/` and it appears in the Tools page automatically.

## Deploy

You need a Linux machine with Docker and Docker Compose, and your media in a folder on it.

**1. Clone and configure**

```bash
git clone https://github.com/Luis-Lourenco/phos.git
cd phos
cp .env.example .env
nano .env
```

Set at minimum:

| Variable | Description |
|---|---|
| `MEDIA_DIR` | Path to your photos/videos folder |
| `USERS` | Admin users, e.g. `alice:password` |
| `POSTGRES_PASSWORD` | Any strong password |
| `API_KEY` | Any random string |

**2. Start**

```bash
mkdir -p data pgdata
docker compose up -d --build
```

Open `http://<your-server>:8080`, sign in, then go to **Admin → Libraries → Add library** and pick your folder. The first scan starts immediately.

## Update

```bash
git pull
docker compose up -d --build
```

Your `.env`, `data/` and `pgdata/` are never touched by an update.

## Licence

[AGPL-3.0](LICENSE)

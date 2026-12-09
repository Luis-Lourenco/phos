<p align="center">
  <img src="docs/identity.webp" width="900" alt="Phos">
</p>

<p align="center">
  <a href="https://github.com/Luis-Lourenco/phos/pkgs/container/phos"><img src="https://img.shields.io/badge/ghcr.io-phos-2496ED?logo=docker&logoColor=white" alt="Docker image"></a>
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

## Docker image

A pre-built image is available on GitHub Container Registry:

```bash
docker pull ghcr.io/luis-lourenco/phos:latest
```

To use it instead of building from source, replace `build: .` with `image: ghcr.io/luis-lourenco/phos:latest` in `docker-compose.yml`.

## Deploy

You need a Linux machine with Docker and Docker Compose, and your media in a folder on it.

**1. Clone and configure**

```bash
git clone https://github.com/Luis-Lourenco/phos.git
cd phos
cp .env.example .env
nano .env
```

`.env` — required fields:

```env
# Path to your photos and videos on the host machine
MEDIA_DIR=/mnt/media

# Admin user(s) — format: name:password  (separate multiple with ;)
USERS=alice:changeme

# Database password
POSTGRES_PASSWORD=changeme

# API key for external integrations
API_KEY=changeme
```

Common optional settings:

```env
# Port (default: 8080)
HTTP_PORT=8080

# Timezone for scheduled scans (default: Europe/Lisbon)
TZ=Europe/London

# Hardware acceleration: qsv | vaapi | v4l2m2m | none
HWACCEL=qsv

# Days before Bin items are permanently deleted (default: 30)
TRASH_DAYS=30
```

See [`.env.example`](.env.example) for the full list of options.

---

**Option A — pre-built image** (fastest, no build step):

```yaml
# docker-compose.yml
name: phos

services:
  db:
    image: postgres:16-alpine
    container_name: phos-db
    restart: unless-stopped
    environment:
      POSTGRES_USER: phos
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: phos
      TZ: ${TZ:-Europe/London}
    volumes:
      - ./pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U phos -d phos"]
      interval: 10s
      timeout: 5s
      retries: 10

  phos:
    image: ghcr.io/luis-lourenco/phos:latest   # pre-built image
    container_name: phos
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    env_file: .env
    environment:
      POSTGRES_HOST: db
      POSTGRES_USER: phos
      POSTGRES_DB: phos
      DATA_DIR: /data
      TZ: ${TZ:-Europe/London}
    ports:
      - "${HTTP_PORT:-8080}:8080"
    volumes:
      - ./data:/data                    # thumbnails and session data
      - ./plugins:/plugins:ro           # your plugin folders
      - ${MEDIA_DIR}:/media             # your photos and videos
    devices:
      - /dev/dri:/dev/dri               # Intel/AMD GPU — remove if no GPU and set HWACCEL=none
      # Raspberry Pi: replace the line above with:
      # - /dev/video10:/dev/video10
      # - /dev/video11:/dev/video11
      # - /dev/video12:/dev/video12
```

Start:

```bash
mkdir -p data pgdata
docker compose up -d
```

---

**Option B — build from source** (gets the very latest code):

```yaml
# docker-compose.yml
name: phos

services:
  db:
    image: postgres:16-alpine
    container_name: phos-db
    restart: unless-stopped
    environment:
      POSTGRES_USER: phos
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: phos
      TZ: ${TZ:-Europe/London}
    volumes:
      - ./pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U phos -d phos"]
      interval: 10s
      timeout: 5s
      retries: 10

  phos:
    build: .                            # builds from the local Dockerfile
    container_name: phos
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    env_file: .env
    environment:
      POSTGRES_HOST: db
      POSTGRES_USER: phos
      POSTGRES_DB: phos
      DATA_DIR: /data
      TZ: ${TZ:-Europe/London}
    ports:
      - "${HTTP_PORT:-8080}:8080"
    volumes:
      - ./data:/data
      - ./plugins:/plugins:ro
      - ${MEDIA_DIR}:/media
    devices:
      - /dev/dri:/dev/dri
```

Start:

```bash
mkdir -p data pgdata
docker compose up -d --build
```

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

## Status

Phos was made public in December 2024 and is in active development. If you want to submit it to a directory that requires 4 months of public history, please check back in April 2025.

## Licence

[AGPL-3.0](LICENSE)

---

<sub>Keywords: self-hosted media server, photo gallery, video streaming, Jellyfin alternative, Photoview alternative, Immich alternative, home server, NAS, Docker, Go, Raspberry Pi, media organiser, photo management, HLS streaming, hardware transcoding</sub>

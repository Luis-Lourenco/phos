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

## What it does

- Reads your existing folder structure as albums — no import, no copy
- Generates thumbnails and streams video to any browser or phone
- Multi-user with per-library access control and a privacy PIN
- Tools to rename, merge, move, clean up and re-encode — with preview and undo
- Runs entirely on your own machine via Docker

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

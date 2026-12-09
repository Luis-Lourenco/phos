#!/bin/bash
set -e

cd "$(dirname "$0")"

echo "→ Pulling latest code..."
git pull origin main

echo "→ Rebuilding and restarting..."
docker compose up -d --build

echo "→ Done. Checking status..."
docker compose ps

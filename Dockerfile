# ---------- build ----------
FROM golang:1.24-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/phos .

# ---------- runtime ----------
FROM debian:bookworm-slim
ARG TARGETARCH

# jellyfin-ffmpeg ships ffmpeg with Intel QSV/VA-API (incl. the iHD driver) and
# Raspberry Pi V4L2 support. If its repo is unreachable we fall back to
# Debian's ffmpeg + Intel media driver (VA-API works, QSV may not).
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates curl gnupg tzdata util-linux python3; \
    mkdir -p /etc/apt/keyrings; \
    if curl -fsSL https://repo.jellyfin.org/jellyfin_team.gpg.key | gpg --dearmor -o /etc/apt/keyrings/jellyfin.gpg \
       && echo "deb [signed-by=/etc/apt/keyrings/jellyfin.gpg] https://repo.jellyfin.org/debian bookworm main" > /etc/apt/sources.list.d/jellyfin.list \
       && apt-get update && apt-get install -y --no-install-recommends jellyfin-ffmpeg7; then \
        echo "using jellyfin-ffmpeg"; \
    else \
        rm -f /etc/apt/sources.list.d/jellyfin.list; \
        sed -i 's/^Components: main$/Components: main non-free non-free-firmware/' /etc/apt/sources.list.d/debian.sources; \
        apt-get update; \
        apt-get install -y --no-install-recommends ffmpeg vainfo; \
        if [ "$TARGETARCH" = "amd64" ]; then apt-get install -y --no-install-recommends intel-media-va-driver-non-free; fi; \
        mkdir -p /usr/lib/jellyfin-ffmpeg; \
        ln -s /usr/bin/ffmpeg /usr/lib/jellyfin-ffmpeg/ffmpeg; \
        ln -s /usr/bin/ffprobe /usr/lib/jellyfin-ffmpeg/ffprobe; \
    fi; \
    apt-get purge -y gnupg; apt-get autoremove -y; \
    rm -rf /var/lib/apt/lists/*

COPY --from=build /out/phos /usr/local/bin/phos
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
# Example plugin; mount your own folder over /plugins to add more.
COPY plugins /plugins
RUN chmod +x /usr/local/bin/entrypoint.sh && mkdir -p /data

ENV LISTEN=:8080 \
    DATA_DIR=/data \
    FFMPEG_PATH=/usr/lib/jellyfin-ffmpeg/ffmpeg \
    FFPROBE_PATH=/usr/lib/jellyfin-ffmpeg/ffprobe \
    LIBVA_DRIVER_NAME=iHD \
    PUID=1000 \
    PGID=1000

EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/phos", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]

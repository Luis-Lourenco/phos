#!/bin/sh
# Starts Phos as PUID:PGID, adding the groups that own the GPU devices
# (/dev/dri for Intel QSV/VA-API, /dev/video* for Raspberry Pi) so hardware
# transcoding works without running as root.
set -e

PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
DATA_DIR="${DATA_DIR:-/data}"

if [ "$(id -u)" = "0" ]; then
    mkdir -p "$DATA_DIR/thumbs"
    chown "$PUID:$PGID" "$DATA_DIR" "$DATA_DIR/thumbs" 2>/dev/null || true
    # Fix ownership of existing thumbnails only when the top folder is wrong (fast path).
    if [ "$(stat -c %u "$DATA_DIR/thumbs")" != "$PUID" ]; then
        chown -R "$PUID:$PGID" "$DATA_DIR" 2>/dev/null || true
    fi

    GROUPS_LIST="$PGID"
    for dev in /dev/dri/renderD* /dev/dri/card* /dev/video*; do
        [ -e "$dev" ] || continue
        g="$(stat -c %g "$dev")"
        case ",$GROUPS_LIST," in *",$g,"*) ;; *) GROUPS_LIST="$GROUPS_LIST,$g" ;; esac
    done
    echo "phos: running as $PUID:$PGID (groups $GROUPS_LIST)"
    exec setpriv --reuid="$PUID" --regid="$PGID" --groups="$GROUPS_LIST" --inh-caps=-all /usr/local/bin/phos "$@"
fi

exec /usr/local/bin/phos "$@"

#!/usr/bin/env bash
# setup.sh - downloads and extracts the Alpine Linux rootfs used by tinydocker.
# Safe to re-run; will skip if rootfs already exists.

set -euo pipefail

ALPINE_VERSION="3.20.3"
ALPINE_MAJOR="3.20"
ARCH="x86_64"
TARBALL="alpine-minirootfs-${ALPINE_VERSION}-${ARCH}.tar.gz"
URL="https://dl-cdn.alpinelinux.org/alpine/v${ALPINE_MAJOR}/releases/${ARCH}/${TARBALL}"


if [ -d "rootfs" ] && [ -f "rootfs/etc/os-release" ]; then
    echo "[setup] rootfs/ already exists, skipping download"
    echo "[setup] (delete rootfs/ if you want to re-download)"
    exit 0
fi

echo "[setup] downloading Alpine ${ALPINE_VERSION} rootfs ($ARCH)"
mkdir -p rootfs
cd rootfs
curl -fsSLO "$URL"

echo "[setup] extracting..."
# sudo because Alpine's tarball contains files owned by various uid/gids
sudo tar -xzf "$TARBALL"
rm "$TARBALL"

cd ..
echo "[setup] done. rootfs/ ready."
echo "[setup] next: go build -o tinydocker && sudo ./tinydocker run /bin/sh"

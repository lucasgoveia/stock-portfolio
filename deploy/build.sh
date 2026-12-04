#!/bin/sh
# Builds the web app and a static linux/amd64 binary into bin/deploy/, next to
# the Dockerfile and compose file. Copy that folder to the server and run
# `docker compose up -d --build` there.
set -eu
cd "$(dirname "$0")/.."
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
mkdir -p bin/deploy
# timetzdata embeds the zone database: the daily job needs America/Sao_Paulo.
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -tags timetzdata -o bin/deploy/stockportfolio ./cmd/stockportfolio
cp deploy/Dockerfile deploy/compose.yml bin/deploy/

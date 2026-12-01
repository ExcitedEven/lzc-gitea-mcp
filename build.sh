#!/bin/sh
# 构建状态页二进制并放进 contentdir（内容最终挂在 /lzcapp/pkg/content/）
set -e
cd "$(dirname "$0")"

rm -rf dist
mkdir -p dist

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -C web -trimpath -ldflags "-s -w" -o ../dist/web .

chmod +x dist/web
ls -lh dist

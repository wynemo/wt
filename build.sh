#!/usr/bin/env bash
set -euo pipefail
go build -ldflags="-s -w" -o wt .
echo "built: wt"

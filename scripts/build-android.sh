#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

version="$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' mygo.json)"
[ -n "$version" ] || { echo "error: missing version in mygo.json" >&2; exit 1; }

go tool mygo build -platform android/arm64
echo "built APK for version $version in build/android/"

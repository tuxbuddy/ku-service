#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tpl="$root/deploy/k8s-home/10-kubuddy-image.yaml.tmpl"
[[ "$#" -eq 3 || "$#" -eq 4 ]] || { echo "usage: $0 <vX.Y.Z> <sha256:...> <file> [repository]" >&2; exit 2; }
tag="$1"
digest="$2"
out="$3"
repo="${4:-ghcr.io/tuxbuddy/kubuddy-service}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || exit 2
[[ "$repo" =~ ^[a-z0-9][a-z0-9.-]*(:[0-9]+)?(/[a-z0-9][a-z0-9._-]*)+$ ]] || exit 2
image="${repo}:${tag}@${digest}"
mkdir -p "$(dirname "$out")"
tmp="$(mktemp "${out}.XXXXXXXX")"
trap 'rm -f "$tmp"' EXIT
sed "s|__KUBUDDY_IMAGE__|${image}|g" "$tpl" > "$tmp"
grep -Fq "image: ${image}" "$tmp"
if grep -q '__KUBUDDY_IMAGE__' "$tmp"; then exit 1; fi
mv "$tmp" "$out"
echo "$out  $image"

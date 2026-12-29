#!/usr/bin/env bash
# Install the verified, matching release archive into a new Docker build context.
set -euo pipefail
cd "$(dirname "$0")/.."
tag="${1:?expected console tag}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
[ ! -e public ] || { echo "refusing to overwrite public/" >&2; exit 1; }
dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
zip="kubuddy-frontend-$tag.zip"
# Published short-name archives are immutable. Never fall back on checksum failure.
case "$tag" in
  v0.6.[1-5]) zip="ku-frontend-$tag.zip" ;;
esac
repo=tuxbuddy/kubuddy-frontend
gh release download "$tag" --repo "$repo" --dir "$dir" --pattern "$zip" --pattern "$zip.sha256"
python3 - "$dir" "$zip" <<'PY'
import hashlib, pathlib, shutil, stat, sys, zipfile
path = pathlib.Path(sys.argv[1]) / sys.argv[2]
expected = path.with_suffix(".zip.sha256").read_text().split()
if expected != [hashlib.sha256(path.read_bytes()).hexdigest(), path.name]:
    raise SystemExit("console archive checksum mismatch")
out = path.parent / "public"
with zipfile.ZipFile(path) as archive:
    for item in archive.infolist():
        p = pathlib.PurePosixPath(item.filename)
        if p.is_absolute() or ".." in p.parts or stat.S_ISLNK(item.external_attr >> 16):
            raise SystemExit("invalid console archive entry")
    archive.extractall(out)
if not (out / "index.html").read_text().strip():
    raise SystemExit("missing console entry")
shutil.move(str(out), "public")
PY

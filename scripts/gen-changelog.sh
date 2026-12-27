#!/usr/bin/env bash
# Release notes live with the code and remain reproducible in a shallow checkout.
set -euo pipefail
cd "$(dirname "$0")/.."
python3 - "$@" <<'PY'
import pathlib, re, sys
if sys.argv[1:] not in ([], ["--check"]):
    raise SystemExit("usage: scripts/gen-changelog.sh [--check]")
entries = {}
for f in pathlib.Path("docs/releases").glob("*.md"):
    if not re.fullmatch(r"v\d+\.\d+\.\d+", f.stem):
        raise SystemExit(f"invalid release file: {f}")
    body = f.read_text(encoding="utf-8").strip()
    if not body.startswith(f"## [{f.stem}] - ") or "\n## " in body or "\n\n" not in body:
        raise SystemExit(f"invalid release notes: {f}")
    entries[tuple(map(int, f.stem[1:].split(".")))] = body
if not entries:
    raise SystemExit("no release notes")
content = "# Changelog\n\n" + "\n\n".join(entries[k] for k in sorted(entries, reverse=True)) + "\n"
out = pathlib.Path("CHANGELOG.md")
if "--check" in sys.argv:
    if not out.is_file() or out.read_text(encoding="utf-8") != content:
        raise SystemExit("stale CHANGELOG.md: run make changelog")
else:
    out.write_text(content, encoding="utf-8")
PY

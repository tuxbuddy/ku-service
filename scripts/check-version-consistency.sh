#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
python3 - <<'PY'
import os, pathlib, re, subprocess
def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()
pattern = r"v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)"
def check(ok, message):
    if not ok:
        raise SystemExit(message)
source = pathlib.Path("pkg/version/version.go").read_text(encoding="utf-8")
version, = re.findall(r'DefaultVersion\s*=\s*"(' + pattern + ')"', source)
log = pathlib.Path("CHANGELOG.md").read_text(encoding="utf-8")
check(log.startswith(f"# Changelog\n\n## [{version}] - "), f"CHANGELOG.md must start with {version}")
check(pathlib.Path(f"docs/releases/{version}.md").is_file(), "missing release notes")
tags = [t for t in git("tag","--list","v*").splitlines() if re.fullmatch(pattern,t)]
def parts(tag):
    return tuple(map(int, tag[1:].split(".")))
latest = max(tags, key=parts, default=None)
check(not latest or parts(version) >= parts(latest), f"{version} precedes published {latest}")
ref = os.getenv("GITHUB_REF", "")
expected = os.getenv("EXPECT_VERSION", "")
if ref.startswith("refs/tags/"):
    check(ref == "refs/tags/" + version, "incorrect GitHub tag")
    expected = expected or version
if expected:
    check(expected == version == latest, f"expected {expected}, source {version}, latest tag {latest}")
    check(git("rev-parse",f"refs/tags/{version}^{{commit}}") == git("rev-parse","HEAD"), "tag is not HEAD")
print(f"KuBuddy {version}, latest tag {latest or 'none'}")
PY

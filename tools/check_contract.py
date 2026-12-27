#!/usr/bin/env python3
"""Verify the checked-in HTTP routes, generated validators and client-facing API groups."""

import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def read_json(name):
    return json.loads((root / name).read_text(encoding="utf-8"))


routes = read_json("idl/routes.meta.json")["routes"]
golden = (root / "router/routes.golden.txt").read_text().splitlines()
expected = []
by_path = {}
for route in routes:
    method = route["http_method"]
    path = route["hertz_path"]
    if path.startswith("/api/"):
        require(re.match(r"^/api/[a-z0-9-]+\.kubuddy\.cn/v4/", path), f"Invalid API group: {path}")
    # Hertz uses GET for page and static catch-alls.
    expected.append(("GET" if method == "ANY" else method) + " " + path)
    by_path[f"{method} {route['spring_path']}"] = route
require(len(set(expected)) == len(routes), "Duplicate method and path")
require(sorted(expected) == golden, f"HTTP metadata differs from router: {sorted(set(expected) ^ set(golden))}")
for api in read_json("analysis/api-map.json")["routes"]:
    require(api["path"] in {route["spring_path"] for route in routes}, f"Unregistered HTTP metadata: {api['path']}")
for key, q in read_json("idl/query-spec.json").items():
    r = by_path.get(key)
    require(r and (q["controller"], q["method"]) == (r["controller"], r["java_method"]), f"Stale query contract: {key}")
for folder in ["idl", "pkg/routemeta", "router", "biz/handler", "model", "etc", "deploy"]:
    for path in (root / folder).rglob("*"):
        if not path.is_file() or path.name.endswith("_test.go") or "evidence" in path.parts:
            continue
        if path.suffix.lower() not in {".go", ".thrift", ".json", ".yaml", ".tmpl", ".sh"}:
            continue
        text = path.read_text(encoding="utf-8").lower()
        require(not any(x in text for x in ("kuboard.cn", "yi-nology/kubuddy", "kuboard_")), f"Retired API in {path}")
with tempfile.TemporaryDirectory() as tmp:
    import shutil
    target = Path(tmp)
    for folder in ("biz/service", "idl", "tools"):
        (target / folder).mkdir(parents=True)
    for rel in ("idl/query-spec.json", "tools/gen_query_spec.py"):
        shutil.copyfile(root / rel, target / rel)
    subprocess.run([sys.executable, "-B", "tools/gen_query_spec.py"], cwd=tmp, check=True)
    name = "biz/service/query_spec_gen.go"
    generated = subprocess.check_output(["gofmt", str(target / name)])
    require(generated == (root / name).read_bytes(), "Stale query validators. Run tools/gen.sh")
print(f"Verified {len(golden)} KuBuddy routes and query bindings")

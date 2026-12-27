#!/usr/bin/env bash
# Regenerate the Hertz bindings without an external project or a shared working directory.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD"
export PATH="$PATH:$HOME/go/bin" GOWORK=off PYTHONDONTWRITEBYTECODE=1
for tool in hz goimports gofmt python3; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 1; }
done
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/tools" "$work/biz/service"
cp -R idl "$work/"
cp tools/{dommap,patch_model,patch_handlers,gen_query_spec}.py "$work/tools/"
cd "$work"
idls=(idl/*.thrift)
module=github.com/tuxbuddy/kubuddy-service
hz new -f -I idl --idl "${idls[0]}" --service kubuddy --sort_router \
  --module "$module" --model_dir model --handler_dir biz/handler --router_dir router \
  --out_dir . --thriftgo template=slim
for f in "${idls[@]:1}"; do
  hz update --idl "$f" --sort_router --module "$module" --model_dir model \
    --handler_dir biz/handler --out_dir . --thriftgo template=slim
done
for f in "${idls[@]}"; do
  domain="$(basename "$f" .thrift)"
  if [ -d "biz/handler/$domain" ]; then
    python3 tools/patch_handlers.py "biz/handler/$domain" idl/routes.meta.json
  fi
done
python3 tools/patch_model.py
python3 tools/gen_query_spec.py
cp "$root/tools/templates/main.go.tmpl" main.go
cp "$root/tools/templates/router.go.tmpl" router.go
goimports -local "$module" -w model biz/handler router >/dev/null
gofmt -w model biz/handler router main.go router.go biz/service/query_spec_gen.go
# Compare the complete generated file set before replacing anything.
python3 - "$root" "${1:-}" <<'PY'
from pathlib import Path
import shutil, sys
root, mode = Path(sys.argv[1]), sys.argv[2]
if mode not in ("", "--check"):
    raise SystemExit("usage: tools/gen.sh [--check]")
items = {Path(p) for p in ["main.go","router.go","router/register.go","biz/service/query_spec_gen.go"]}
stale=set()
for f in Path("idl").glob("*.thrift"):
    for prefix in ("biz/handler","router","model"):
        folder=Path(prefix)/f.stem
        generated=set(folder.glob("*.go"))
        items.update(generated)
        for existing in (root/folder).glob("*.go"):
            rel=existing.relative_to(root)
            if rel not in generated and "Code generated" in existing.read_text()[:400]:
                stale.add(rel)
if len(items) < 10:
    raise SystemExit("incomplete generated output")
changed=[p for p in sorted(items) if not (root/p).exists() or p.read_bytes() != (root/p).read_bytes()]
for p in changed:
    print("update",p)
for p in sorted(stale):
    print("stale generated file",p)
if mode=="--check":
    sys.exit(int(bool(changed or stale)))
if stale:
    raise SystemExit("review stale generated files before retrying")
for p in changed:
    (root/p).parent.mkdir(exist_ok=True, parents=True)
    shutil.copyfile(p,root/p)
PY
cd "$root"
if [ "${1:-}" != "--check" ]; then
  cp idl/routes.meta.json pkg/routemeta/routes.meta.json
  make mcp-manifest
fi
make gates contract-check
go test ./router ./pkg/routemeta ./pkg/mcp

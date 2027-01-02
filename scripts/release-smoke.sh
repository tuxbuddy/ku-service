#!/usr/bin/env bash
# Offline release gates; never targets an existing cluster or registry.
set -uo pipefail
cd "$(dirname "$0")/.."
PASS=0
FAIL=0
ok()   { PASS=$((PASS+1)); printf '  ✓ %s\n' "$*"; }
bad()  { FAIL=$((FAIL+1)); printf '  ✗ %s\n' "$*"; }
sec()  { printf '\n== %s\n' "$*"; }

# 断言某个文件包含某个字符串
has() { # has <file> <pattern> <说明>
  if grep -qE -- "$2" "$1" 2>/dev/null; then ok "$3"; else bad "$3"; fi
}
hasnt() { # hasnt <file> <pattern> <说明>（只看真正的命令行，注释里的示例不算）
  if grep -vE '^[[:space:]]*#' "$1" 2>/dev/null | grep -qE -- "$2"; then bad "$3"; else ok "$3"; fi
}

sec "1) 版本门禁（触发段：发布版本不能凭空造）"
if EXPECT_VERSION=v99.0.0 ./scripts/check-version-consistency.sh >/dev/null 2>&1; then
  bad "EXPECT_VERSION=v99.0.0 竟然通过了（门禁形同虚设）"
else
  ok "错误的 EXPECT_VERSION 被拦下"
fi
if ./scripts/check-version-consistency.sh >/dev/null 2>&1; then
  ok "本地开发态（无 EXPECT_VERSION）通过"
else
  bad "本地开发态门禁误报"
fi
if latest="$(git describe --tags --exact-match HEAD 2>/dev/null)" && [ -n "$latest" ]; then
  if EXPECT_VERSION="$latest" ./scripts/check-version-consistency.sh >/dev/null; then
    ok "HEAD tag matches source"
  else
    bad "HEAD tag differs from release metadata"
  fi
fi
if ./scripts/gen-changelog.sh --check >/dev/null 2>&1; then
  ok "CHANGELOG 与 发布说明一致"
else
  bad "CHANGELOG 与 发布说明不一致（跑 ./scripts/gen-changelog.sh）"
fi

sec "1b) Bash 3.2 变量语法（变量后紧跟全角标点必须加花括号）"
# Bash 3.2 按字节解析变量名：未加花括号的变量紧跟全角括号/逗号时会把多字节字符当变量名一部分，
# set -u 下报 unbound variable（#141）。全仓 .sh 静态扫描防回潮。
BADVARS=$(python3 - <<'PY'
import os, re
pat = re.compile(r'\$([A-Za-z_][A-Za-z0-9_]*)(?=[^\x00-\x7f])')
hits = []
for dp, _, fs in os.walk('.'):
    if dp.startswith('./.git') or '/.git' in dp:
        continue
    for f in fs:
        if not f.endswith('.sh'):
            continue
        p = os.path.join(dp, f)
        for i, line in enumerate(open(p, encoding='utf-8', errors='replace'), 1):
            for m in pat.finditer(line):
                hits.append(f"{p}:{i} -> {m.group(0)}")
if hits:
    print('\n'.join(sorted(hits)))
PY
)
if [ -z "$BADVARS" ]; then
  ok '未发现「$VAR 紧跟全角标点」的写法'
else
  bad '发现 Bash 3.2 不安全的变量写法（请改为 ${VAR} 形态）：'
  printf '%s\n' "$BADVARS" | sed 's/^/      /'
fi

sec "2) Release 工作流契约（制品段：tag 唯一性 / 不可覆盖 / 可回溯）"
WF=.github/workflows/release.yml
has "$WF" 'Verify release tag exists and matches HEAD' "存在「发布 tag 必须存在且指向本次提交」校验"
has "$WF" 'gh release view' "存在「Release 已存在则拒绝覆盖」校验"
has "$WF" 'pkg/version.commit=' "ldflags 注入 commit"
has "$WF" 'pkg/version.buildTime=' "ldflags 注入 buildTime"
has "$WF" 'build-manifest.json' "产出逐产物 sha256 清单（build-manifest.json）"
has "$WF" 'attest-build-provenance' "产出 SLSA provenance 溯源"
has "$WF" 'pkg/version.version=' "ldflags 注入 version"
has "$WF" 'mktemp -d .*RUNNER_TEMP' "多平台构建使用工作区外的临时目录"
hasnt "$WF" '-o[[:space:]]+"?(\./)?dist/' "构建期间不向 dist 写入二进制"
has "$WF" 'go version -m .*vcs\.modified=false' "逐个检查二进制的 Git 工作区标记"

sec "2b) 镜像流水线契约（release-image.yml）"
WFF=.github/workflows/release-image.yml
has "$WFF" 'ref: refs/tags/.*steps\.version\.outputs\.tag' "镜像流水线检出目标版本标签"
has "$WFF" 'ref: .*needs\.resolve\.outputs\.commit' "按目标标签的提交构建镜像"
has "$WFF" 'build-args:' "镜像构建传 build-args（VERSION/GIT_COMMIT/BUILD_TIME）"
has "$WFF" 'VERSION=.*needs\.resolve\.outputs\.tag' "镜像 build-args 的 VERSION 取已校验的版本 tag"
for field in 'GIT_COMMIT=' 'org\.opencontainers\.image\.revision=' 'COMMIT: '; do
  has "$WFF" "${field}.*needs\\.resolve\\.outputs\\.commit" "镜像元数据 $field 使用同一提交"
done
hasnt "$WFF" 'github\.sha' "镜像版本信息不取手动触发时的分支提交"
has "$WFF" 'dist/deploy/kubuddy-%s\.yaml' "摘要中给出制品里的实际清单路径"
hasnt "$WFF" 'created = os\.environ\.get\("BUILD_TIME"' "不再保留未注入的 BUILD_TIME 死读取"

sec "3) 产物元数据保命（链接器会删掉没被引用的包级变量）"
has main.go 'version\.Commit\(\)' "main.go 引用 version.Commit()（否则 -X commit 静默失效）"
has main.go 'version\.BuildTime\(\)' "main.go 引用 version.BuildTime()"
has tools/templates/main.go.tmpl 'version\.Commit\(\)' "main.go 模板同步（避免重新生成后回退）"

sec "4) 镜像与部署清单"
hasnt "$WFF" 'ghcr[.]io/tuxbuddy/ku-service' "镜像发布流程不再引用旧仓库"
hasnt "$WFF" 'fetch-console|kubuddy-frontend|ku-frontend' "服务端镜像发布不下载控制台"
hasnt Dockerfile '/(app|src)/public|fetch-console|kubuddy-frontend' "服务端镜像不包含控制台"
has .dockerignore '^public/?$' "构建上下文排除静态目录"
hasnt deploy/k8s-home/10-kubuddy-image.yaml.tmpl 'STATIC_LOCATIONS|/app/public' "服务端模板不依赖静态目录"
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
digest="sha256:$(printf '%064d' 0)"
render=./scripts/render-deploy-manifest.sh
if "$render" v0.6.6 "$digest" "$out/kubuddy.yaml" >/dev/null; then
  has "$out/kubuddy.yaml" "image: ghcr.io/tuxbuddy/kubuddy-service:v0.6.6@$digest" "镜像按摘要固定"
  has "$out/kubuddy.yaml" "name: kubuddy-install" "初始化凭据由外部 Secret 注入"
  has "$out/kubuddy.yaml" 'path: /readyz' "就绪探针"
  has "$out/kubuddy.yaml" 'name: kubuddy-rpc' "内部 RPC 服务"
else
  bad "部署清单渲染失败"
fi
has "$out/kubuddy.yaml" '^  name: kubuddy-service$' "新安装使用完整名称"
if KUBUDDY_LEGACY_NAMES=1 "$render" v0.6.6 "$digest" "$out/legacy.yaml" >/dev/null; then
  has "$out/legacy.yaml" '^  name: ku-service$' "保留旧 Deployment 名称"
  has "$out/legacy.yaml" 'image: ghcr.io/tuxbuddy/kubuddy-service:' "旧选择器不改写镜像"
  if [ "$(grep -c 'app: ku-service$' "$out/legacy.yaml")" -eq 5 ]; then
    ok "兼容模式下 Pod 与两个 Service 的标签一致"
  else
    bad "兼容选择器不一致"
  fi
else
  bad "兼容清单渲染失败"
fi
if KUBUDDY_LEGACY_NAMES=invalid "$render" v0.6.6 "$digest" "$out/invalid.yaml" 2>/dev/null; then
  bad "不应接受无效的命名模式"
fi
if "$render" v0.6.6 sha256:bad "$out/bad.yaml" || "$render" v123 "$digest" "$out/bad.yaml" ||
   "$render" v0.6.6 "$digest" "$out/bad.yaml" "image|invalid" || [ -f "$out/bad.yaml" ]; then
  bad "错误输入不应产出部署文件"
else
  ok "已拒绝非法版本、摘要和仓库"
fi
printf '%s passed, %s failed\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]

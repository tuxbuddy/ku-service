package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	coreclient "k8s.io/client-go/kubernetes/typed/core/v1"

	"github.com/tuxbuddy/kubuddy-service/pkg/response"
)

const (
	fileEditLimit    = 256 << 10
	fileArchiveLimit = 16 << 20
	fileUnpackLimit  = 64 << 20
	fileListLimit    = 2000
)

var filePermission = regexp.MustCompile("^[0-7]{3}$")
var fileDigest = regexp.MustCompile("^[a-f0-9]{64}$")

type podFileAction struct {
	Operation string  `json:"operation"`
	Container string  `json:"container"`
	PodUID    string  `json:"podUID"`
	Path      string  `json:"path"`
	Target    string  `json:"target"`
	Mode      string  `json:"mode"`
	Content   *string `json:"content,omitempty"`
	Digest    string  `json:"digest"`
}
type podFileEntry struct {
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Type     string `json:"type"`
	Bytes    int64  `json:"bytes"`
	Modified int64  `json:"modified"`
	Owner    string `json:"owner"`
}
type fileExecFn func([]string, io.Reader, int) ([]byte, error)

// Discard any excess instead of accumulating an unbounded response from a pod.
// Expose only Write, not bytes.Buffer.ReadFrom, so io.Copy cannot bypass the cap.
type fileOutput struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
}

func (w *fileOutput) Write(p []byte) (int, error) {
	n := len(p)
	if left := w.limit - w.buffer.Len(); n > left {
		w.overflow = true
		p = p[:left]
	}
	_, _ = w.buffer.Write(p)
	return n, nil
}

func validPodPath(p string, root bool) bool {
	return utf8.ValidString(p) && len(p) <= fileTransferMaxPathLength && path.IsAbs(p) && !strings.ContainsRune(p, 0) && path.Clean(p) == p && (root || p != "/")
}
func (a podFileAction) validate() error {
	if !validPodPath(a.Path, a.Operation == "list") {
		return errors.New("请指定容器内规范绝对路径，禁止对根目录执行操作")
	}
	switch a.Operation {
	case "list", "read", "mkdir", "remove":
	case "rename", "copy", "pack", "unpack":
		if !validPodPath(a.Target, false) || a.Target == a.Path || strings.HasPrefix(a.Target, a.Path+"/") {
			return errors.New("请输入新的目标路径，不能位于源目录中")
		}
	case "chmod":
		if !filePermission.MatchString(a.Mode) {
			return errors.New("权限必须为 3 位八进制数")
		}
	case "write":
		if a.Content == nil || !utf8.ValidString(*a.Content) || !fileDigest.MatchString(a.Digest) || len(*a.Content) > fileEditLimit || strings.ContainsRune(*a.Content, 0) {
			return errors.New("只允许编辑不超过 256 KiB 的 UTF-8 文本，请先读取原文")
		}
	default:
		return errors.New("未知文件操作")
	}
	return nil
}

// No path, filename or file content is interpolated into shell source.
func fileScript(script string, argv ...string) []string {
	return append([]string{"sh", "-ec", script, "ku-files"}, argv...)
}

const listPodDirectory = `
cd "$1"
[ -r . ] || { echo '目录不可读' >&2;exit 1; }
i=0
for f in ./* ./.[!.]* ./..?*; do
 [ -e "$f" ] || [ -L "$f" ] || continue
 i=$((i+1))
 [ "$i" -le "$2" ] || { printf 'truncated\0';break; }
 if [ -L "$f" ]; then t=link
 elif [ -d "$f" ]; then t=directory
 elif [ -f "$f" ]; then t=file
 else t=other;fi
 info=$(stat -c '%a %s %Y %u:%g' "$f") || continue
 printf '%s\0%s %s\0' "${f#./}" "$t" "$info"
done
`
const requireOrdinary = `[ ! -L "$1" ] && [ -f "$1" ] || { echo '需要普通文件' >&2;exit 1; }
`
const noOverwrite = `if [ -e "$2" ] || [ -L "$2" ];then echo '目标路径已存在' >&2;exit 1;fi
`
const savePodText = requireOrdinary + `
verify(){
 x=$(sha256sum < "$1")
 [ "${x%% *}" = "$2" ]
}
verify "$1" "$2" || { echo '文件已变更，请重新读取' >&2;exit 1; }
umask 077
tmp=$(mktemp "${1%/*}/.ku-edit.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
cp -p "$1" "$tmp"
cat > "$tmp"
verify "$tmp" "$3" || { echo '上传不完整，未替换原文件' >&2;exit 1; }
verify "$1" "$2" || { echo '文件已变更，请重新读取' >&2;exit 1; }
mv -f "$tmp" "$1"
`

func parsePodDirectory(raw []byte) ([]podFileEntry, bool, error) {
	fields := bytes.Split(raw, []byte{0})
	items := make([]podFileEntry, 0, len(fields)/2)
	truncated := false
	if len(fields[len(fields)-1]) != 0 {
		return nil, false, errors.New("目录列表不完整")
	}
	fields = fields[:len(fields)-1]
	if len(fields)%2 == 1 && string(fields[len(fields)-1]) == "truncated" {
		truncated = true
		fields = fields[:len(fields)-1]
	}
	if len(fields)%2 != 0 {
		return nil, false, errors.New("目录信息异常")
	}
	for i := 0; i < len(fields); i += 2 {
		name := string(fields[i])
		info := strings.Fields(string(fields[i+1]))
		if !utf8.ValidString(name) || name == "." || name == ".." || name == "" || strings.Contains(name, "/") || len(info) != 5 {
			truncated = true
			continue
		}
		size, e1 := strconv.ParseInt(info[2], 10, 64)
		mtime, e2 := strconv.ParseInt(info[3], 10, 64)
		if e1 != nil || e2 != nil {
			truncated = true
			continue
		}
		items = append(items, podFileEntry{Name: name, Type: info[0], Mode: info[1], Bytes: size, Modified: mtime, Owner: info[4]})
	}
	return items, truncated, nil
}

// Rebuild the archive, stripping PAX metadata, link/device entries, owners,
// special permissions and absolute/traversal names before extraction in a new directory.
func safePodArchive(raw []byte) ([]byte, error) {
	if len(raw) > fileArchiveLimit {
		return nil, errors.New("压缩包超过 16 MiB")
	}
	var src io.Reader = bytes.NewReader(raw)
	if bytes.HasPrefix(raw, []byte{0x1f, 0x8b}) {
		gz, err := gzip.NewReader(src)
		if err != nil {
			return nil, err
		}
		defer func() { _ = gz.Close() }()
		src = gz
	}
	input := &io.LimitedReader{R: src, N: fileUnpackLimit + 1}
	tr := tar.NewReader(input)
	out := bytes.NewBuffer(nil)
	tw := tar.NewWriter(out)
	seen := map[string]bool{}
	for i := 0; ; i++ {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if i >= fileListLimit || header.Size < 0 || int64(out.Len())+header.Size > fileUnpackLimit {
			return nil, errors.New("解压只支持 2000 项以内、展开不超过 64 MiB 的归档")
		}
		name := path.Clean(header.Name)
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
			return nil, errors.New("压缩包含链接、设备或不支持的条目")
		}
		if name == "." && header.Typeflag == tar.TypeDir && (header.Name == "." || header.Name == "./") {
			continue
		}
		if name == "" || name == "." || path.IsAbs(name) || !utf8.ValidString(name) || strings.ContainsAny(name, "\\\x00") || len(name) > fileTransferMaxPathLength || seen[name] {
			return nil, errors.New("压缩包存在绝对路径、无效路径或重名文件")
		}
		if slices.Contains(strings.Split(header.Name, "/"), "..") {
			return nil, errors.New("压缩包路径不得包含 ..")
		}
		seen[name] = true
		mode := header.Mode & 0777
		if header.Typeflag == tar.TypeDir {
			mode |= 0700
		}
		if err = tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Typeflag: header.Typeflag, Size: header.Size}); err != nil {
			return nil, err
		}
		if _, err = io.CopyN(tw, tr, header.Size); err != nil {
			return nil, err
		}
	}
	// tar returns EOF before the gzip footer. Drain the bounded reader to verify
	// the checksum, including archives with unused padding after the last entry.
	if _, err := io.Copy(io.Discard, input); err != nil || input.N == 0 {
		return nil, errors.New("归档不完整、校验失败或展开超过 64 MiB")
	}
	if len(seen) == 0 {
		return nil, errors.New("空压缩包或未识别的格式")
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if out.Len() > fileUnpackLimit {
		return nil, errors.New("展开超过 64 MiB")
	}
	return out.Bytes(), nil
}

func runFileAction(a podFileAction, run fileExecFn) (map[string]any, error) {
	if err := a.validate(); err != nil {
		return nil, err
	}
	requirePlainPath := `[ ! -L "$1" ] && { [ -f "$1" ] || [ -d "$1" ]; } || { echo '只支持普通文件或目录' >&2;exit 1; }
`
	var command []string
	var stdin io.Reader
	switch a.Operation {
	case "list":
		raw, err := run(fileScript(listPodDirectory, a.Path, strconv.Itoa(fileListLimit)), nil, 2<<20)
		if err != nil {
			return nil, err
		}
		items, truncated, err := parsePodDirectory(raw)
		return map[string]any{"items": items, "truncated": truncated}, err
	case "read":
		raw, err := run(fileScript(requireOrdinary+`head -c 262145 "$1"`, a.Path), nil, fileEditLimit+1)
		if err != nil {
			return nil, err
		}
		if len(raw) > fileEditLimit || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return nil, errors.New("只支持不超过 256 KiB 的 UTF-8 文本，请下载查看")
		}
		return map[string]any{"content": string(raw), "digest": fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
	case "mkdir":
		command = []string{"mkdir", a.Path}
	case "remove":
		command = fileScript(`if [ -L "$1" ] || [ -f "$1" ];then rm "$1";else rmdir "$1";fi`, a.Path)
	case "rename":
		command = fileScript(noOverwrite+`mv "$1" "$2"`, a.Path, a.Target)
	case "copy":
		command = fileScript(noOverwrite+requirePlainPath+`cp -RP "$1" "$2"`, a.Path, a.Target)
	case "chmod":
		command = fileScript(requirePlainPath+`chmod "$2" "$1"`, a.Path, a.Mode)
	case "write":
		stdin = strings.NewReader(*a.Content)
		command = fileScript(savePodText, a.Path, a.Digest, fmt.Sprintf("%x", sha256.Sum256([]byte(*a.Content))))
	case "pack":
		command = fileScript(noOverwrite+requirePlainPath+`
umask 077
set -C
tar -czf - -C "$3" "./$4" > "$2"`, a.Path, a.Target, path.Dir(a.Path), path.Base(a.Path))
	case "unpack":
		raw, err := run(fileScript(requireOrdinary+`head -c 16777217 "$1"`, a.Path), nil, fileArchiveLimit+1)
		if err != nil {
			return nil, err
		}
		safe, err := safePodArchive(raw)
		if err != nil {
			return nil, err
		}
		stdin = bytes.NewReader(safe)
		command = fileScript(noOverwrite+`
umask 077
tmp=$(mktemp "${2%/*}/.ku-archive.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
cat > "$tmp"
x=$(sha256sum < "$tmp")
[ "${x%% *}" = "$3" ] || { echo '传输不完整，未解压' >&2;exit 1; }
mkdir "$2"
tar -xf "$tmp" -C "$2"`, a.Path, a.Target, fmt.Sprintf("%x", sha256.Sum256(safe)))
	}
	_, err := run(command, stdin, 16<<10)
	return map[string]any{"operation": a.Operation}, err
}

// Every operation requires pods/exec, including listing. The audit stores only
// the verb and pod identity. Neither file contents nor paths enter URL parameters.
func (s *Services) podFileActions(ctx context.Context, c *app.RequestContext) {
	clusterID, ns, pod := c.Param("clusterId"), c.Param("namespace"), c.Param("pod")
	if len(validation.IsDNS1123Subdomain(pod)) != 0 || len(validation.IsDNS1123Label(ns)) != 0 || len(validation.IsDNS1123Label(clusterID)) != 0 {
		response.Fail(c, http.StatusBadRequest, "Pod 标识不正确")
		return
	}
	if err := s.assertFileTransferExec(ctx, c, clusterID, ns, pod, "FILE"); err != nil {
		s.writeFileTransferError(c, err)
		return
	}
	var a podFileAction
	if len(c.Request.Body()) > 2<<20 || !utf8.Valid(c.Request.Body()) || json.Unmarshal(c.Request.Body(), &a) != nil || a.Container != "" && len(validation.IsDNS1123Label(a.Container)) != 0 {
		response.Fail(c, http.StatusBadRequest, "文件操作参数不正确")
		return
	}
	if err := a.validate(); err != nil {
		response.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.Header("Cache-Control", "no-store")
	defer func() {
		s.auditFileTransfer(ctx, c, clusterID, ns, pod, "FILE_"+strings.ToUpper(a.Operation), c.Response.StatusCode(), "")
	}()
	cfg, err := s.fileTransferRestConfig(clusterID)
	if err != nil {
		s.writeFileTransferError(c, err)
		return
	}
	client, err := coreclient.NewForConfig(cfg)
	if err != nil {
		response.Fail(c, http.StatusBadGateway, "连接集群失败")
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	obj, err := client.Pods(ns).Get(checkCtx, pod, metav1.GetOptions{})
	if err != nil {
		response.Fail(c, http.StatusBadGateway, "未能核对 Pod 身份，请刷新")
		return
	}
	if a.PodUID != string(obj.UID) && (a.Operation != "list" || a.PodUID != "") {
		response.Fail(c, http.StatusConflict, "Pod 已变更，请重新打开文件浏览器")
		return
	}
	if a.Container == "" && len(obj.Spec.Containers) > 0 {
		a.Container = obj.Spec.Containers[0].Name
	}
	result, err := runFileAction(a, func(cmd []string, input io.Reader, limit int) ([]byte, error) {
		out := &fileOutput{limit: limit}
		_, e := s.fileTransferExec(clusterID, ns, pod, a.Container, cmd, input, out, 45*time.Second)
		if e != nil {
			return nil, e
		}
		if out.overflow {
			return nil, errors.New("容器响应超过操作大小限制")
		}
		return out.buffer.Bytes(), nil
	})
	if err != nil {
		s.writeFileTransferError(c, err)
		return
	}
	result["podUID"] = string(obj.UID)
	result["container"] = a.Container
	response.OK(c, result)
}

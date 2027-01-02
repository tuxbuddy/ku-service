package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestPodFileValidationAndArguments(t *testing.T) {
	text := "hello"
	for _, a := range []podFileAction{
		{Operation: "remove", Path: "/"}, {Operation: "mkdir", Path: "/a/../b"},
		{Operation: "list", Path: "relative"}, {Operation: "read", Path: "/a\x00b"},
		{Operation: "copy", Path: "/a", Target: "/a/b"}, {Operation: "rename", Path: "/a", Target: "/a"},
		{Operation: "chmod", Path: "/a", Mode: "4755"}, {Operation: "chmod", Path: "/a", Mode: "888"},
		{Operation: "write", Path: "/a", Content: &text}, {Operation: "write", Path: "/a", Content: new(strings.Repeat("a", fileEditLimit+1)), Digest: strings.Repeat("0", 64)},
		{Operation: "exec", Path: "/a"},
	} {
		if _, err := runFileAction(a, func([]string, io.Reader, int) ([]byte, error) {
			t.Fatal("invalid action reached exec")
			return nil, nil
		}); err == nil {
			t.Fatalf("accepted invalid %s %s", a.Operation, a.Path)
		}
	}
	path := "/tmp/中文 '$HOME' ; x\nnew"
	var original = "原文\n"
	out, err := runFileAction(podFileAction{Operation: "read", Path: path}, func(cmd []string, _ io.Reader, limit int) ([]byte, error) {
		if cmd[4] != path || strings.Contains(cmd[2], path) || limit != fileEditLimit+1 {
			t.Fatal("path must be a separate argument")
		}
		return []byte(original), nil
	})
	if err != nil || out["content"] != original || out["digest"] != fmt.Sprintf("%x", sha256.Sum256([]byte(original))) {
		t.Fatalf("unexpected read %v %v", out, err)
	}
	_, err = runFileAction(podFileAction{Operation: "write", Path: path, Content: &text, Digest: out["digest"].(string)}, func(cmd []string, in io.Reader, _ int) ([]byte, error) {
		data, err := io.ReadAll(in)
		if err != nil || string(data) != text || cmd[4] != path || cmd[5] != out["digest"] || cmd[6] != fmt.Sprintf("%x", sha256.Sum256(data)) {
			t.Fatal("write must bind original and new contents")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{{0xff}, {'a', 0}, make([]byte, fileEditLimit+1)} {
		if _, err := runFileAction(podFileAction{Operation: "read", Path: path}, func([]string, io.Reader, int) ([]byte, error) { return bad, nil }); err == nil {
			t.Fatal("binary or oversized file accepted")
		}
	}
}
func TestPodFileDirectoryAndLimits(t *testing.T) {
	entries, more, err := parsePodDirectory([]byte("a b\nc\x00file 640 5 42 1:2\x00..data\x00link 777 18 42 0:0\x00truncated\x00"))
	if err != nil || !more || len(entries) != 2 || entries[0].Name != "a b\nc" || entries[1].Type != "link" || entries[0].Bytes != 5 {
		t.Fatal(entries, more, err)
	}
	if _, _, err := parsePodDirectory([]byte("broken\x00file 640 5")); err == nil {
		t.Fatal("accepted partial list")
	}
	entries, more, err = parsePodDirectory([]byte("../no\x00file 640 5 42 1:2\x00"))
	if err != nil || len(entries) != 0 || !more {
		t.Fatal("accepted invalid name")
	}
	var output = fileOutput{limit: 3}
	n, err := io.Copy(&output, struct{ io.Reader }{strings.NewReader("abcdefg")})
	if err != nil || n != 7 || output.buffer.String() != "abc" || !output.overflow {
		t.Fatal(n, err, output.buffer.Len())
	}
}
func TestPodFileArchive(t *testing.T) {
	archive := func(kind byte, names ...string) []byte {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, name := range names {
			head := &tar.Header{Name: name, Mode: 06754, Uid: 1000, Gid: 123, Typeflag: kind}
			if kind == tar.TypeReg {
				head.Size = 3
			}
			if kind == tar.TypeLink || kind == tar.TypeSymlink {
				head.Linkname = "elsewhere"
			}
			if err := tw.WriteHeader(head); err != nil {
				t.Fatal(err)
			}
			if head.Size > 0 {
				if _, err := tw.Write([]byte("abc")); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	raw := archive(tar.TypeReg, "./sub/file")
	safe, err := safePodArchive(raw)
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(safe))
	header, err := reader.Next()
	if err != nil || header.Name != "sub/file" || header.Mode != 0754 || header.Uid != 0 || header.Gid != 0 {
		t.Fatalf("unexpected header %v %v", header, err)
	}
	contents, err := io.ReadAll(reader)
	if err != nil || string(contents) != "abc" {
		t.Fatal("file contents changed")
	}
	if _, err := safePodArchive(safe); err != nil {
		t.Fatal("plain tar must work", err)
	}
	for _, bad := range [][]byte{
		archive(tar.TypeSymlink, "foo"), archive(tar.TypeLink, "foo"), archive(tar.TypeFifo, "foo"),
		archive(tar.TypeReg, "sub/../foo"), archive(tar.TypeReg, "/foo"), archive(tar.TypeReg, "a", "./a"),
		archive(tar.TypeReg, "one\\two"), nil, raw[:len(raw)-3],
	} {
		if _, err := safePodArchive(bad); err == nil {
			t.Fatal("unsafe archive was accepted")
		}
		calls := 0
		_, err := runFileAction(podFileAction{Operation: "unpack", Path: "/tmp/a", Target: "/tmp/b"}, func([]string, io.Reader, int) ([]byte, error) { calls++; return bad, nil })
		if err == nil || calls != 1 {
			t.Fatal("extracted an invalid archive")
		}
	}
}

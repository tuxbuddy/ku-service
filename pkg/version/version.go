// Package version exposes KuBuddy product and build metadata.
package version

import (
	"fmt"
	"runtime"
)

// DefaultVersion is used by development builds.
const DefaultVersion = "v0.10.1"

var (
	// version 由 ldflags -X 注入。
	version = DefaultVersion
	// commit 由 ldflags -X 注入（git rev-parse --short HEAD）。
	commit = ""
	// buildTime 由 ldflags -X 注入（RFC3339）。
	buildTime = ""
)

// Version 返回本产品的版本号（带 v 前缀的 semver，如 v0.1.1）。
func Version() string {
	if version == "" {
		return DefaultVersion
	}
	return version
}

// Commit 返回构建时的 git commit（短 SHA）；未注入时返回空串。
func Commit() string { return commit }

// BuildTime 返回构建时间（RFC3339）；未注入时返回空串。
func BuildTime() string { return buildTime }

// Info 是版本信息的完整视图，用于诊断输出与官网版本页。
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit,omitempty"`
	BuildTime string `json:"buildTime,omitempty"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
}

// Get 返回当前构建的版本信息快照。
func Get() Info {
	return Info{
		Version:   Version(),
		Commit:    commit,
		BuildTime: buildTime,
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}

// String 返回适合展示的一行版本摘要。
func (i Info) String() string {
	s := i.Version
	if i.Commit != "" {
		s += " (" + i.Commit + ")"
	}
	return s
}

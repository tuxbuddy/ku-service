package sysconf

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestDefaultBrandingMatchesUpstream 钉住 ConfigBranding 的默认值与键序。
//
// 真相源：
//   - cn/kubuddy/systemconfig/config/ConfigBranding.java:10-34（字段声明序 = 键序）；
//   - 原版 19080 实测 GET /api/anonymous.kubuddy.cn/v4/branding：
//     {"title":"Kubuddy","paletteId":"kubuddy","productName":"Kubernetes 多集群管理",
//     "foot":"https://tuxbuddy.github.io/kubuddy/","favicon":"data:image/png;base64,...",
//     "terminalTheme":{...},"gaEnabled":true}
//
// 复刻端差异只有两处，且都是本项目口径：
//  1. title 由 Kubuddy 改成 KuBuddy；
//  2. favicon 不预置（原版由安装器写入 data URI）⇒ 空串，前端回落本地静态 logo。
func TestDefaultBrandingMatchesUpstream(t *testing.T) {
	cfg := DefaultBranding()
	if cfg.Title != "KuBuddy" {
		t.Errorf("title = %q, want KuBuddy", cfg.Title)
	}
	if cfg.PaletteID != "kubuddy" {
		t.Errorf("paletteId = %q, want kubuddy", cfg.PaletteID)
	}
	if cfg.ProductName != "Kubernetes 多集群管理" {
		t.Errorf("productName = %q", cfg.ProductName)
	}
	if cfg.Foot != "https://tuxbuddy.github.io/kubuddy/" {
		t.Errorf("foot = %q, want kubuddy 官网地址（品牌统一：页脚不得指向上游 kubuddy.cn）", cfg.Foot)
	}
	if cfg.Favicon != "" {
		t.Errorf("favicon = %q, want 空串（由前端回落本地 logo）", cfg.Favicon)
	}
	if cfg.TerminalTheme == nil || cfg.TerminalTheme.ThemeName != "AtelierSulphurpool" {
		t.Errorf("terminalTheme = %+v", cfg.TerminalTheme)
	}
	if cfg.GaEnabled == nil || !*cfg.GaEnabled {
		t.Errorf("gaEnabled = %v, want true", cfg.GaEnabled)
	}
}

// TestBrandingJSONKeyOrder 钉住匿名 /branding 响应的键序。
//
// 原版返回整个 ConfigBranding 对象（AnonymousController.java:43-49），Jackson 按
// 字段声明序输出 ⇒ 复刻端的 Go 结构体声明序必须同序，否则差分台会看到键序差异。
func TestBrandingJSONKeyOrder(t *testing.T) {
	raw, err := json.Marshal(DefaultBranding())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	order := []string{
		`"title"`,
		`"paletteId"`,
		`"productName"`,
		`"foot"`,
		`"favicon"`,
		`"terminalTheme"`,
		`"gaEnabled"`,
	}
	s := string(raw)
	prev := -1
	prevKey := ""
	for _, key := range order {
		idx := strings.Index(s, key)
		if idx < 0 {
			t.Fatalf("响应体缺少键 %s：%s", key, s)
		}
		if idx <= prev {
			t.Fatalf("键序错误：%s 应排在 %s 之后，实际响应体=%s", key, prevKey, s)
		}
		prev = idx
		prevKey = key
	}
}

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNacosDrain(t *testing.T) {
	const key = "KUBUDDY_NACOS_DRAIN"
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("")
	if err != nil || cfg.NacosDrain != 0 {
		t.Fatalf("unexpected default: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("nacos:\n  drain: 40s\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(path)
	if err != nil || cfg.NacosDrain != 40*time.Second {
		t.Fatalf("YAML drain: %v", err)
	}
	for _, d := range []time.Duration{0, 36 * time.Second, 2 * time.Minute} {
		t.Setenv(key, d.String())
		cfg, err := Load(path)
		if err != nil || cfg.NacosDrain != d {
			t.Fatalf("override %s: %v", d, err)
		}
	}
	for _, v := range []string{"-1s", "121s"} {
		t.Setenv(key, v)
		if _, err := Load(path); err == nil {
			t.Fatalf("accepted %q", v)
		}
	}
}

package config

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestClusterSyncScopesYAMLDecode(t *testing.T) {
	const raw = `
kubuddy:
  cluster_sync_scopes:
    observer-uid:
      - core/namespaces
      - core/nodes
    publisher-uid: live
`
	var fc fileConfig
	if err := yaml.Unmarshal([]byte(raw), &fc); err != nil {
		t.Fatalf("decode file config: %v", err)
	}
	if fc.Kubuddy == nil || fc.Kubuddy.ClusterSyncScopes == nil {
		t.Fatal("cluster_sync_scopes not decoded")
	}
	scopes := *fc.Kubuddy.ClusterSyncScopes
	if len(scopes) != 2 || !slices.Equal(scopes["observer-uid"].Resources, []string{"core/namespaces", "core/nodes"}) || scopes["observer-uid"].Live {
		t.Fatalf("unexpected observer scope: %+v", scopes)
	}
	if !scopes["publisher-uid"].Live || len(scopes["publisher-uid"].Resources) != 0 {
		t.Fatalf("unexpected live scope: %+v", scopes)
	}

	var nc NacosConfig
	if err := yaml.Unmarshal([]byte(raw), &nc); err != nil {
		t.Fatalf("decode nacos config: %v", err)
	}
	if nc.Kubuddy == nil || nc.Kubuddy.ClusterSyncScopes == nil || len(*nc.Kubuddy.ClusterSyncScopes) != 2 {
		t.Fatalf("nacos cluster_sync_scopes not decoded: %+v", nc.Kubuddy)
	}
}

func TestClusterSyncScopesYAMLRejectsLegacyJSONAndBadShapes(t *testing.T) {
	cases := map[string]string{
		"legacy json string": "kubuddy:\n  cluster_sync_scopes: '{\"cluster-1\":[\"pods\"]}'\n",
		"plain scalar":       "kubuddy:\n  cluster_sync_scopes:\n    a: everything\n",
		"null value":         "kubuddy:\n  cluster_sync_scopes:\n    a: null\n",
		"mapping value":      "kubuddy:\n  cluster_sync_scopes:\n    a:\n      live: true\n",
		"non string list":    "kubuddy:\n  cluster_sync_scopes:\n    a: [1, 2]\n",
		"duplicate uid":      "kubuddy:\n  cluster_sync_scopes:\n    a: live\n    a:\n      - core/pods\n",
	}
	for name, raw := range cases {
		var fc fileConfig
		if err := yaml.Unmarshal([]byte(raw), &fc); err == nil {
			t.Errorf("accepted invalid cluster_sync_scopes (%s): %s", name, raw)
		}
	}
}

func TestClusterSyncScopesYAMLEmptyClears(t *testing.T) {
	var fc fileConfig
	if err := yaml.Unmarshal([]byte("kubuddy:\n  cluster_sync_scopes: {}\n"), &fc); err != nil {
		t.Fatal(err)
	}
	if fc.Kubuddy == nil || fc.Kubuddy.ClusterSyncScopes == nil || len(*fc.Kubuddy.ClusterSyncScopes) != 0 {
		t.Fatal("empty mapping must decode as present empty scopes")
	}
	c := &Config{ClusterSyncScopes: ClusterSyncScopes{"a": {Live: true}}}
	c.ClusterSyncScopes = *fc.Kubuddy.ClusterSyncScopes
	if len(c.ClusterSyncScopes) != 0 {
		t.Fatal("empty mapping did not clear scopes")
	}
}

func TestClusterSyncScopesLegacyEnvIgnored(t *testing.T) {
	t.Setenv("KUBUDDY_CLUSTER_SYNC_SCOPES", `{"cluster-1":["pods"]}`)
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.ClusterSyncScopes) != 0 {
		t.Fatalf("legacy JSON env must not be read: %+v", c.ClusterSyncScopes)
	}
}

package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ClusterSyncScopes 是 `kubuddy.cluster_sync_scopes` 的 YAML 映射：键为集群
// 连接 UID，值为该连接的缓存同步范围。
//
// 写法（原生 YAML，不使用内嵌 JSON 字符串）：
//
//	kubuddy:
//	  cluster_sync_scopes:
//	    observer-uid:
//	      - core/namespaces
//	      - core/pods
//	    publisher-uid: live
//
// 标量 `live` 表示仅实时访问（不落缓存）；字符串序列表示只同步列出的资源。
type ClusterSyncScopes map[string]ClusterSyncScope

// UnmarshalYAML 严格解码映射：键必须是字符串集群 UID，值交给
// ClusterSyncScope.UnmarshalYAML；显式 null、重复 UID 一律拒绝。
func (s *ClusterSyncScopes) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		*s = nil
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("第 %d 行：cluster_sync_scopes 必须是映射（集群 UID → live 或资源列表）", node.Line)
	}
	out := make(ClusterSyncScopes, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valueNode := node.Content[i], node.Content[i+1]
		if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" || keyNode.Value == "" {
			return fmt.Errorf("第 %d 行：集群 UID 必须是非空字符串", keyNode.Line)
		}
		id := keyNode.Value
		if _, dup := out[id]; dup {
			return fmt.Errorf("第 %d 行：重复的集群 UID %q", keyNode.Line, id)
		}
		if valueNode.Kind == yaml.ScalarNode && valueNode.Tag == "!!null" {
			return fmt.Errorf("第 %d 行：集群 %q 需要 live 或非空资源列表", valueNode.Line, id)
		}
		var spec ClusterSyncScope
		if err := valueNode.Decode(&spec); err != nil {
			return fmt.Errorf("第 %d 行：集群 %q 的范围非法: %w", valueNode.Line, id, err)
		}
		out[id] = spec
	}
	*s = out
	return nil
}

// ClusterSyncScope 是单个集群的同步范围：Live=true（YAML 写 `live`）或
// Resources 非空（YAML 字符串序列）。两者互斥，语义校验由服务层启动期执行。
type ClusterSyncScope struct {
	Live      bool
	Resources []string
}

// UnmarshalYAML 只接受两种形态：标量 `live`，或字符串序列。
func (s *ClusterSyncScope) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!str" && node.Value == liveImportStatus {
			s.Live = true
			s.Resources = nil
			return nil
		}
		return fmt.Errorf("第 %d 行：期望 live 或资源字符串序列，实际是 %s", node.Line, describeYAMLNode(node))
	case yaml.SequenceNode:
		for _, item := range node.Content {
			if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
				return fmt.Errorf("第 %d 行：资源列表必须全部是字符串（group/resource）", item.Line)
			}
		}
		var resources []string
		if err := node.Decode(&resources); err != nil {
			return fmt.Errorf("第 %d 行：资源列表必须是字符串序列: %w", node.Line, err)
		}
		s.Live = false
		s.Resources = resources
		return nil
	default:
		return fmt.Errorf("第 %d 行：期望 live 或资源字符串序列，实际是 %s", node.Line, describeYAMLNode(node))
	}
}

func describeYAMLNode(node *yaml.Node) string {
	switch node.Kind {
	case yaml.MappingNode:
		return "映射"
	case yaml.SequenceNode:
		return "序列"
	case yaml.AliasNode:
		return "别名"
	default:
		if strings.TrimSpace(node.Value) == "" {
			return node.ShortTag()
		}
		return fmt.Sprintf("%q", node.Value)
	}
}

const liveImportStatus = "live"

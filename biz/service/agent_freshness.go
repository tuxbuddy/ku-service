package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/mcp"
	"github.com/tuxbuddy/kubuddy-service/pkg/orderedmap"
)

// Only a digest is persisted with the preflight result. No object contents
// or resourceVersion are included in approval baselines.
type agentBaseline struct {
	Format      string `json:"format"`
	Hash        string `json:"hash,omitempty"`
	Missing     bool   `json:"missing,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
	version     string
	applied     *string // exact API response for rollback, never persisted as part of the baseline
}

func agentFingerprint(body []byte) (string, string, error) {
	var obj map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&obj); err != nil {
		return "", "", err
	}
	meta, _ := obj["metadata"].(map[string]any)
	rv, _ := meta["resourceVersion"].(string)
	if meta == nil || rv == "" {
		return "", "", errors.New("目标对象缺少版本")
	}
	delete(obj, "status")
	for _, key := range []string{"resourceVersion", "managedFields", "generation", "selfLink"} {
		delete(meta, key)
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), rv, nil
}

func agentReadBaseline(u *auth.User, t agentTarget) (agentBaseline, error) {
	b := agentBaseline{Format: "ku-object/v1"}
	if t.Name == "" || t.Cluster == "" || t.Resource == "" {
		b.Unavailable = "没有单一目标"
		return b, nil
	}
	for _, v := range []string{t.APIGroup, t.Resource, t.Namespace, t.Name} {
		if v == "." || v == ".." || strings.ContainsAny(v, "\\/?#%\x00") {
			return b, errors.New("对象标识无效")
		}
	}
	authority, err := mcpAuthority(u)
	if err != nil {
		return b, errors.New("无法校验目标对象读取权限")
	}
	if !mcpCanK8sScoped(authority, t.APIGroup, t.Resource, authz.VerbGet, t.Cluster, t.Namespace) {
		b.Unavailable = "没有对象读取权限"
		return b, nil
	}
	cl, err := mcpClusterClient(t.Cluster)
	if err != nil {
		return b, errors.New("无法连接目标集群")
	}
	body, status, err := mcpDo(cl, http.MethodGet, mcpK8sPathV(cl, t.APIGroup, t.Resource, t.Namespace, t.Name), nil)
	if err != nil {
		return b, errors.New("无法读取目标对象")
	}
	switch status {
	case http.StatusNotFound:
		b.Missing = true
	case http.StatusOK:
		b.Hash, b.version, err = agentFingerprint(body)
	default:
		return b, fmt.Errorf("读取目标对象失败 (HTTP %d)", status)
	}
	return b, err
}

func agentStepBaseline(st *db.TableMCPChangePlanStep) *agentBaseline {
	var baseline agentBaseline
	if st.DryRunRespBody == nil || json.Unmarshal([]byte(*st.DryRunRespBody), &baseline) != nil || baseline.Format != "ku-object/v1" {
		return nil
	}
	return &baseline
}

func agentCompareBaseline(old, current agentBaseline) error {
	if current.Unavailable != "" {
		return errors.New(current.Unavailable)
	}
	if old.Missing != current.Missing || old.Hash != current.Hash {
		return errors.New("计划生成后目标对象已被修改，请重新创建计划")
	}
	return nil
}

func agentCheckFreshness(u *auth.User, st *db.TableMCPChangePlanStep) (*agentBaseline, error) {
	old := agentStepBaseline(st)
	// Legacy plans, collections and write-only principals have no baseline.
	// These steps are never eligible for automatic approval.
	if old == nil || old.Unavailable != "" {
		return nil, nil
	}
	t := agentStepTarget(st)
	current, err := agentReadBaseline(u, t)
	if err == nil {
		err = agentCompareBaseline(*old, current)
	}
	if err != nil {
		return nil, fmt.Errorf("步骤 %d %s/%s/%s/%s: %w", st.Seq, t.Cluster, t.Namespace, t.Resource, t.Name, err)
	}
	return &current, nil
}

// This internal typed value cannot be supplied in the client's JSON arguments.
func agentGuardPatch(patch *orderedmap.Map, args map[string]any) {
	if b, _ := args["__kuGuard"].(*agentBaseline); b != nil && b.version != "" {
		patch.Put("metadata", orderedmap.New().Put("resourceVersion", b.version))
	}
}

func agentToolSucceeded(content *orderedmap.Map, text string) bool {
	if content == nil {
		return false
	}
	if bad, _ := content.Get("isError"); bad == true {
		return false
	}
	var result struct {
		Success *bool `json:"success"`
	}
	return json.Unmarshal([]byte(text), &result) == nil && result.Success != nil && *result.Success
}

func (s *Services) agentToolAvailable(tool, cluster string) bool {
	info, found := mcp.Find(tool)
	if !found {
		// Locally registered handlers may have no public MCP descriptor.
		// Append still requires membership in planStepAllowedTools.
		return mcpHandlers[tool] != nil && (s.Conf == nil || len(s.Conf.LoadMcp().ToolsWhiteList) == 0 || mcpNameInList(s.Conf.LoadMcp().ToolsWhiteList, tool))
	}
	if s.Conf == nil {
		return true
	}
	cfg := s.Conf.LoadMcp()
	return (len(cfg.ToolsWhiteList) == 0 || mcpNameInList(cfg.ToolsWhiteList, tool)) && s.mcpCapabilityIsVisible(&info.Meta, cluster)
}

// The value returned here is used as an optimistic write precondition, not
// merely for display. A delete/recreate, missing snapshot or later edit blocks
// automatic rollback. Status changes made by controllers are allowed.
func agentRollbackVersion(before, after, live []byte) (string, error) {
	identity := func(raw []byte) string {
		var obj struct {
			Metadata struct {
				UID string `json:"uid"`
			} `json:"metadata"`
		}
		if json.Unmarshal(raw, &obj) != nil {
			return ""
		}
		return obj.Metadata.UID
	}
	id := identity(before)
	if id == "" || identity(after) != id || identity(live) != id {
		return "", errors.New("无法确认快照属于当前对象，请人工复核")
	}
	expected, _, err := agentFingerprint(after)
	if err != nil {
		return "", errors.New("执行后快照不完整")
	}
	actual, rv, err := agentFingerprint(live)
	if err != nil || actual != expected {
		return "", errors.New("执行后对象已被修改，请人工复核")
	}
	return rv, nil
}

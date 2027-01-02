package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

func agentScaleFixture() (sysconf.AgentRule, agentActor, agentTarget) {
	rule := sysconf.AgentRule{ID: "scale-qa", Users: []string{"u"}, Groups: []string{"qa"}, Clients: []string{"editor"}, Clusters: []string{"c"}, Namespaces: []string{"ns"}, Tools: []string{"scale_workload"}, Resources: []string{"deployments"}, MinReplicas: new(1), MaxReplicas: new(3)}
	actor := agentActor{User: "u", Groups: []string{"qa"}, Client: "editor"}
	target := agentTargetFromArgs("scale_workload", map[string]any{"clusterId": "c", "namespace": "ns", "kind": "Deployment", "name": "web", "replicas": float64(2)})
	return rule, actor, target
}
func TestAgentPolicyValidation(t *testing.T) {
	rule, _, _ := agentScaleFixture()
	if err := validateAgentPolicy(&sysconf.AgentPolicy{Mode: "enforce", Allow: []sysconf.AgentRule{rule}}); err != nil {
		t.Fatal(err)
	}
	for _, patch := range []func(*sysconf.AgentRule){
		func(r *sysconf.AgentRule) { r.Users = nil; r.Groups = nil },
		func(r *sysconf.AgentRule) { r.Clusters = nil },
		func(r *sysconf.AgentRule) { r.MinReplicas = new(0) },
		func(r *sysconf.AgentRule) { r.MaxReplicas = nil },
		func(r *sysconf.AgentRule) { r.MinReplicas = new(4) },
		func(r *sysconf.AgentRule) { r.Names = []string{"*"} },
		func(r *sysconf.AgentRule) { r.Tools = []string{"delete_k8s"}; r.MinReplicas = nil; r.MaxReplicas = nil },
	} {
		other := rule
		patch(&other)
		if validateAgentPolicy(&sysconf.AgentPolicy{Mode: "enforce", Allow: []sysconf.AgentRule{other}}) == nil {
			t.Errorf("accepted invalid rule %+v", other)
		}
	}
	for _, data := range []string{
		`{"approvalPolicy":{"mode":"enforce","deny":[{"id":"d","name":["typo"]}]}}`,
		`{"approvalPolicy":{"mode":"wrong"}}`,
		`{"approvalPolicy":{"mode":"shadow","deny":[{"id":"d"},{"id":"d"}]}}`,
		`{"approvalPolicy":{"mode":"enforce","outputSchema":true}}`,
	} {
		if err := validateAgentConfig([]byte(data)); err == nil {
			t.Errorf("accepted invalid policy %s", data)
		}
	}
}
func TestAgentDecisions(t *testing.T) {
	rule, a, target := agentScaleFixture()
	p := &sysconf.AgentPolicy{Mode: "enforce", Allow: []sysconf.AgentRule{rule}}
	evaluate := func(verified bool, steps ...agentTarget) agentDecision { return agentEvaluate(p, a, steps, verified) }
	if d := evaluate(true, target); d.Decision != agentAllow || d.Would != agentAllow {
		t.Fatal(d)
	}
	if evaluate(false, target).Decision != agentManual || evaluate(true).Decision != agentManual {
		t.Fatal("missing baseline or empty steps approved")
	}
	for _, patch := range []func(*agentTarget){
		func(t *agentTarget) { t.Namespace = "other" }, func(t *agentTarget) { t.Replicas = new(4) }, func(t *agentTarget) { t.Danger = DangerHigh }, func(t *agentTarget) { t.APIGroup = "other" }, func(t *agentTarget) { t.Name = "" },
	} {
		other := target
		patch(&other)
		if d := evaluate(true, target, other); d.Decision != agentManual {
			t.Fatal(d)
		}
	}
	a.Groups = nil
	if d := evaluate(true, target); d.Decision != agentManual {
		t.Fatal(d)
	}
	a.Groups = []string{"qa"}
	p.Deny = []sysconf.AgentRule{{ID: "block", Names: []string{"web"}}}
	if d := evaluate(false, target); d.Decision != agentDeny || len(d.RuleIDs) != 1 || d.RuleIDs[0] != "block" {
		t.Fatal(d)
	}
	p.Mode = "shadow"
	if d := evaluate(true, target); d.Decision != agentManual || d.Would != agentDeny {
		t.Fatal(d)
	}
	p.Deny[0].Disabled = true
	if d := evaluate(true, target); d.Decision != agentManual || d.Would != agentAllow {
		t.Fatal(d)
	}
	p.Mode = "off"
	if d := evaluate(true, target); d.Decision != agentManual || d.Would != agentManual {
		t.Fatal(d)
	}
}
func TestAgentFreshness(t *testing.T) {
	raw := `{"metadata":{"uid":"u","resourceVersion":"1","generation":1,"managedFields":[1]},"spec":{"x":9007199254740992},"status":{"ready":true}}`
	hash, rv, err := agentFingerprint([]byte(raw))
	if err != nil || hash == "" || rv != "1" {
		t.Fatal(hash, rv, err)
	}
	same, rv, err := agentFingerprint([]byte(`{"metadata":{"uid":"u","resourceVersion":"2"},"spec":{"x":9007199254740992}}`))
	if err != nil || same != hash || rv != "2" {
		t.Fatalf("status and metadata churn should be ignored")
	}
	for _, modified := range []string{strings.Replace(raw, `"u"`, `"v"`, 1), strings.Replace(raw, "9007199254740992", "9007199254740993", 1)} {
		cur, _, err := agentFingerprint([]byte(modified))
		if err != nil || agentCompareBaseline(agentBaseline{Hash: hash}, agentBaseline{Hash: cur}) == nil {
			t.Fatal("replaced or edited object was missed")
		}
	}
	if agentCompareBaseline(agentBaseline{Missing: true}, agentBaseline{Hash: hash}) == nil || agentCompareBaseline(agentBaseline{}, agentBaseline{Unavailable: "no access"}) == nil {
		t.Fatal("unexpected fresh result")
	}
	if _, _, err := agentFingerprint([]byte(`{"metadata":{}}`)); err == nil {
		t.Fatal("missing version")
	}
	for _, bad := range []string{`{"success": false}`, `{}`, `{"success":"true"}`, "non-json"} {
		if agentToolSucceeded(mcpPlanText(bad), bad) {
			t.Errorf("accepted %s", bad)
		}
	}
}
func TestAgentFinalizeSnapshot(t *testing.T) {
	s := newTaskSummaryServices(t)
	now := time.Now()
	for _, tc := range []struct{ id, decision, expected string }{{"a", agentAllow, "APPROVED"}, {"b", agentManual, "PENDING"}, {"d", agentDeny, "REJECTED"}} {
		taskSummarySeedPlan(t, s, tc.id, "u", "CREATED", now, new(now.Add(time.Minute)))
		taskSummarySeedStep(t, s, "s"+tc.id, tc.id, "a")
		plan := &db.TableMCPChangePlan{ID: tc.id, UserID: "u"}
		decision := agentDecision{Decision: tc.decision}
		if err := s.agentFinalize(plan, nil, decision); err == nil {
			t.Fatal("concurrently appended step inherited approval")
		}
		steps, err := s.mcpPlanStepsRows(plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.agentFinalize(plan, steps, decision); err != nil {
			t.Fatal(err)
		}
		if plan.Status != tc.expected || (derefStr(plan.ApprovalToken) != "") != (tc.decision == agentAllow) {
			t.Fatalf("unexpected transition %s %s", tc.id, plan.Status)
		}
		if err := s.agentFinalize(plan, steps, decision); err == nil {
			t.Fatal("finalized twice")
		}
	}
}
func TestAgentManualReviewIsolated(t *testing.T) {
	s := newTaskSummaryServices(t)
	if err := s.DB.AutoMigrate(&db.TableMCPEventCursor{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, id := range []string{"a", "b", "c"} {
		taskSummarySeedPlan(t, s, id, "u", "PENDING", now, nil)
	}
	taskSummarySeedPlan(t, s, "other", "v", "PENDING", now, nil)
	if _, err := agentLockedPlans(s.DB, "u", []string{"a", "other"}); err == nil {
		t.Fatal("mixed owners")
	}
	rows, err := agentLockedPlans(s.DB, "u", []string{"b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		if err := agentRecord(s.DB, &rows[i], agentGroupingEvent, agentGroup{ID: "manual:one", Title: "合并"}); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := s.agentReviewGroups("u", rows)
	if err != nil || len(groups) != 2 || groups["a"].ID != groups["b"].ID {
		t.Fatal(groups, err)
	}
	if err := agentRecord(s.DB, &rows[0], agentGroupingEvent, agentGroup{ID: "manual:a", Title: "独立"}); err != nil {
		t.Fatal(err)
	}
	groups, err = s.agentReviewGroups("u", rows)
	if err != nil || groups["a"].ID != "manual:a" || groups["b"].ID != "manual:one" {
		t.Fatal(groups, err)
	}
	if err := agentRecord(s.DB, &rows[0], agentGroupingEvent, agentGroup{}); err != nil {
		t.Fatal(err)
	}
	groups, err = s.agentReviewGroups("u", rows)
	if err != nil || len(groups) != 1 || groups["b"].ID != "manual:one" {
		t.Fatal(groups, err)
	}
	other, err := s.agentReviewGroups("v", rows)
	if err != nil || len(other) != 0 {
		t.Fatal(other, err)
	}
}
func TestAgentMCPStreamAndSession(t *testing.T) {
	const sid = "session-qa-one"
	mcpStoreSession(&mcpSession{ID: sid, UserID: "user"})
	if !mcpSessionOwnedBy(sid, "user") || mcpSessionOwnedBy(sid, "other") || mcpSessionOwnedBy(sid, "") {
		t.Fatal("invalid session binding")
	}
	c := app.NewContext(0)
	c.Request.Header.Set("Mcp-Session-Id", sid)
	mcpRecordClientInfo("session/"+sid, map[string]any{"clientInfo": map[string]any{"name": "editor"}})
	mcpRecordClientInfo("user", map[string]any{"clientInfo": map[string]any{"name": "other-client"}})
	if mcpRequestClient(c, "user").name != "editor" {
		t.Fatal("another client changed this session")
	}
	released := 0
	stream := &mcpKeepalive{valid: func() bool { return true }, closed: make(chan struct{}), deadline: time.Now().Add(time.Second), pending: ": start\n\n", interval: time.Millisecond, release: func() { released++ }}
	b := make([]byte, len(": start\n\n: heartbeat\n\n"))
	if _, err := io.ReadFull(stream, b); err != nil || !bytes.Contains(b, []byte(": heartbeat")) {
		t.Fatal("heartbeat", err)
	}
	_ = stream.Close()
	_ = stream.Close()
	if _, err := stream.Read(b); !errors.Is(err, io.EOF) || released != 1 {
		t.Fatal("close", released, err)
	}
}
func TestAgentMCPEventScope(t *testing.T) {
	const prefix = "k8s://demo/qa"
	raw := `{"scope":{"clusterId":"c1","namespace":"qa","resource":"secrets"},"type":"MODIFIED","uri":"k8s://demo/qa/Secret/one","object":{"data":{"value":"private"},"metadata":{"name":"one","annotations":{"key":"private"}}}}`
	authority := &authz.Authority{Namespace: map[string]map[string]map[string]bool{"api->secrets": {"c1->qa": {"list": true}}}}
	out := mcpVisibleEvent(authority, raw, prefix)
	if !json.Valid([]byte(out)) || strings.Contains(out, "private") || strings.Contains(out, "scope") || !strings.Contains(out, `"name":"one"`) {
		t.Fatal(out)
	}
	if msg := mcpResourceNotification(out, prefix); !strings.Contains(msg, "notifications/resources/updated") || strings.Contains(msg, "object") {
		t.Fatal(msg)
	}
	for _, other := range []string{strings.ReplaceAll(raw, "qa", "other"), strings.Replace(raw, "c1", "c2", 1), strings.Replace(raw, "secrets", "pods", 1), strings.Replace(raw, "scope", "ignored", 1)} {
		if mcpVisibleEvent(authority, other, "k8s://demo") != "" {
			t.Fatal("unexpected event outside the subscription authority")
		}
	}
	if mcpVisibleEvent(authority, raw, prefix+"/Secret/one") != "" {
		t.Fatal("exact subscription requires get")
	}
}

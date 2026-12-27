package service

import (
	"testing"
	"time"

	"github.com/yi-nology/kubuddy-service/pkg/db"
)

func TestAppendPreflightedSteps(t *testing.T) {
	s := newPlanSecServices(t)
	planID, owner := mcpShortUID(), mcpShortUID()
	seedSecPlan(t, s, planID, owner, "CREATED", "", new(time.Now().Add(time.Hour)))
	checkDraft(t, s, planID, owner)
}

// Use actual storage reads for the approval flags. The database columns use
// integer values, while MCP responses and the domain model use booleans.
func checkDraft(t *testing.T, s *Services, planID, owner string) {
	t.Helper()
	step := func() *db.TableMCPChangePlanStep {
		return &db.TableMCPChangePlanStep{
			ID: mcpShortUID(), PlanID: planID, ToolName: "patch_k8s", Approved: true, Status: "PENDING",
			DangerLevel: new("MEDIUM"), DryRunStatusCode: new(0), ApplyStatusCode: new(0),
		}
	}
	if s.appendPreflightedStep("other", step()) == nil {
		t.Fatal("accepted a different owner")
	}
	for seq := 1; seq <= 2; seq++ {
		row := step()
		if err := s.appendPreflightedStep(owner, row); err != nil || row.Seq != seq {
			t.Fatalf("step %d: seq=%d err=%v", seq, row.Seq, err)
		}
	}
	rows, err := s.mcpPlanStepsRows(planID)
	if err != nil || len(rows) != 2 || rows[0].Seq != 1 || rows[1].Seq != 2 {
		t.Fatalf("unexpected step sequence: %v", err)
	}
	for _, row := range rows {
		if !row.Approved || row.DryRunUnsupported || row.Status != "PENDING" {
			t.Fatal("incorrect defaults")
		}
	}
	plan, err := s.loadPlan(planID)
	if err != nil || derefStr(plan.DangerLevel) != "MEDIUM" {
		t.Fatalf("risk not persisted: %v", err)
	}
	if err = s.DB.Model(plan).Update("status", "PENDING").Error; err != nil {
		t.Fatal(err)
	}
	if s.appendPreflightedStep(owner, step()) == nil {
		t.Fatal("accepted a step after submission")
	}
	plan.Status = "PENDING"
	if err = s.approvePlanStepsAndHeader(plan, rows, []string{rows[1].ID}, secUser(owner)); err != nil {
		t.Fatal(err)
	}
	final, err := s.mcpPlanStepsRows(planID)
	if err != nil || len(final) != 2 || final[0].Approved || final[0].Status != "SKIPPED" || !final[1].Approved || final[1].Status != "PENDING" {
		t.Fatalf("unexpected partial approval: %v", err)
	}
}

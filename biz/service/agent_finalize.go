package service

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// Serialize against appendPreflightedStep on the parent. Steps are immutable
// while CREATED and can only be appended. A changed count invalidates the
// decision, so a concurrently added step can never inherit an approval.
func (s *Services) agentFinalize(plan *db.TableMCPChangePlan, steps []db.TableMCPChangePlanStep, d agentDecision) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var row db.TableMCPChangePlan
		q := tx.Where("id = ? AND user_id = ? AND status = ?", plan.ID, plan.UserID, "CREATED")
		if tx.Name() != "sqlite" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.Take(&row).Error; err != nil {
			return errors.New("计划已更改，请重新加载")
		}
		var count int64
		if err := tx.Model(&db.TableMCPChangePlanStep{}).Where("plan_id = ?", row.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 || int(count) != len(steps) {
			return errors.New("计划步骤已更改，请重新提交")
		}
		now := time.Now()
		if row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
			return errors.New("计划已过期")
		}
		updates := map[string]any{"status": "PENDING"}
		if d.Decision == agentAllow || d.Decision == agentDeny {
			updates["status"] = "REJECTED"
			updates["approver_user_id"] = "policy"
			updates["approved_at"] = now
			if d.Decision == agentAllow {
				updates["status"] = "APPROVED"
				updates["approval_token"] = newApprovalToken()
				updates["expires_at"] = now.Add(planApprovedTTL)
			}
		}
		res := tx.Model(&db.TableMCPChangePlan{}).Where("id = ? AND status = ?", plan.ID, "CREATED").Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("计划状态已变化")
		}
		return tx.Where("id = ?", row.ID).Take(plan).Error
	})
}

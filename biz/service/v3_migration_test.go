package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func migrationFixture(t *testing.T, existing bool) (*Services, *v3Plan) {
	t.Helper()
	s := newTaskSummaryServices(t)
	if err := s.DB.AutoMigrate(&db.TableUser{}, &db.TableGroup{}, &db.TableUserGroup{}, &db.TableRole{}, &db.TableGroupRole{}, &db.TableCluster{}); err != nil {
		t.Fatal(err)
	}
	if existing {
		createMigrationCluster(t, s, "before")
	}
	p := &v3Plan{
		Users:    []v3User{{Username: "alice", FullName: "Migrated"}, {Username: "admin", FullName: "do not import"}},
		Clusters: []string{"test"},
		Platform: v3Stage{
			Groups:      []v3Group{{Name: "team"}, {Name: "administrators"}},
			Memberships: []v3Membership{{Username: "alice", Group: "team"}, {Username: "admin", Group: "team"}, {Username: "alice", Group: "administrators"}},
		},
		Kubernetes: v3Stage{
			Roles:    []v3Role{{Name: "v3-reader", Scope: "namespace", Rules: []snapshotRuleOut{{APIGroup: "api", Resource: "configmaps", Verbs: []string{"list", "get"}}}}},
			Bindings: []v3Binding{{Role: "v3-reader", Group: "team", Cluster: "test", Namespace: "qa"}},
		},
	}
	return s, p
}

func createMigrationCluster(t *testing.T, s *Services, id string) {
	t.Helper()
	if err := s.DB.Create(&db.TableCluster{ID: id, Name: "test", APIServerURL: "https://api.test", ImportType: "token"}).Error; err != nil {
		t.Fatal(err)
	}
}

func previewMigration(t *testing.T, s *Services, p *v3Plan) string {
	t.Helper()
	r, err := s.v3Process(context.Background(), p, "", nil, false)
	if err != nil || len(r.Digest) != 64 || r.Applied || r.GrantsApplied {
		t.Fatalf("preview %v %+v", err, r)
	}
	return r.Digest
}

func assertMigrationCount(t *testing.T, s *Services, model any, want int64) {
	t.Helper()
	var n int64
	if err := s.DB.Model(model).Count(&n).Error; err != nil || n != want {
		t.Fatalf("count %T got %d want %d: %v", model, n, want, err)
	}
}

func TestV3MigrationPreviewProtectedAccountsAndReplay(t *testing.T) {
	s, p := migrationFixture(t, true)
	ctx := context.Background()
	expected := previewMigration(t, s, p)
	assertMigrationCount(t, s, &db.TableUser{}, 0)
	assertMigrationCount(t, s, &db.TableGroupRole{}, 0)
	for i := range 2 {
		report, err := s.v3Process(ctx, p, expected, nil, true)
		if err != nil || !report.Applied || !report.GrantsApplied {
			t.Fatalf("apply %v %+v", err, report)
		}
		for _, m := range []any{&db.TableUser{}, &db.TableGroup{}, &db.TableUserGroup{}, &db.TableRole{}, &db.TableGroupRole{}} {
			assertMigrationCount(t, s, m, 1)
		}
		var u db.TableUser
		if err := s.DB.First(&u).Error; err != nil || derefStr(u.Username) != "alice" || derefStr(u.Password) == "" || u.PasswordExpiryDate == nil {
			t.Fatalf("unexpected migrated user: %v", err)
		}
		var grant db.TableGroupRole
		if err := s.DB.First(&grant).Error; err != nil || grant.ScopeCluster != "before" || grant.ScopeNamespace != "qa" {
			t.Fatalf("wrong scope %v", err)
		}
		if i == 0 {
			if _, err := s.v3Process(ctx, p, expected, nil, true); err == nil {
				t.Fatal("stale digest accepted")
			}
		}
		expected = previewMigration(t, s, p)
	}
}

func TestV3MigrationProtectsExistingIdentity(t *testing.T) {
	s, p := migrationFixture(t, true)
	u := db.TableUser{ID: "local", Username: new("alice"), FullName: new("Local"), Email: new("old@example.test"), Password: new("old-hash"), Status: "disabled", Source: "dao", MFASecret: new("local-factor")}
	if err := s.DB.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	expected := previewMigration(t, s, p)
	// The action is still "conflict", but the record has changed since preview.
	if err := s.DB.Model(&u).Update("full_name", "Other").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.v3Process(ctx, p, expected, nil, true); err == nil {
		t.Fatal("stale conflict accepted")
	}
	for _, update := range []bool{false, true} {
		p.UpdateProfiles = update
		r, err := s.v3Process(ctx, p, previewMigration(t, s, p), nil, true)
		if err != nil || !r.GrantsApplied {
			t.Fatalf("profile %v %+v", err, r)
		}
		raw, _ := json.Marshal(r)
		if strings.Contains(string(raw), "old-hash") || strings.Contains(string(raw), "local-factor") {
			t.Fatal("private fields in report")
		}
		var row db.TableUser
		want := "Other"
		if update {
			want = "Migrated"
		}
		if err := s.DB.First(&row).Error; err != nil || row.Status != "disabled" || derefStr(row.FullName) != want || derefStr(row.Password) != "old-hash" || derefStr(row.MFASecret) != "local-factor" {
			t.Fatalf("changed protected account fields: %v", err)
		}
	}
}

func TestV3MigrationClusterIdentity(t *testing.T) {
	for _, existing := range []bool{true, false} {
		s, p := migrationFixture(t, existing)
		expected := previewMigration(t, s, p)
		if existing {
			if err := s.DB.Model(&db.TableCluster{}).Where("name = ?", "test").Update("id", "after").Error; err != nil {
				t.Fatal(err)
			}
		} else {
			createMigrationCluster(t, s, "after")
		}
		for _, created := range []map[string]string{nil, {"test": "wrong"}, {"test": "after"}} {
			report, err := s.v3Process(context.Background(), p, expected, created, true)
			if !existing && created["test"] == "after" {
				if err != nil || !report.GrantsApplied {
					t.Fatalf("imported cluster %v %+v", err, report)
				}
			} else {
				if err == nil {
					t.Fatal("target substitution accepted")
				}
				assertMigrationCount(t, s, &db.TableUser{}, 0)
			}
		}
	}
}

func TestV3MigrationRollbackPerStage(t *testing.T) {
	for _, stage := range []string{"platform", "kubernetes"} {
		s, p := migrationFixture(t, true)
		table := "kb_u_user_group"
		if stage == "kubernetes" {
			table = "kb_u_group_role"
		}
		if err := s.DB.Exec("CREATE TRIGGER abort_write BEFORE INSERT ON " + table + " BEGIN SELECT RAISE(ABORT, 'test write failure'); END").Error; err != nil {
			t.Fatal(err)
		}
		report, err := s.v3Process(context.Background(), p, previewMigration(t, s, p), nil, true)
		if stage == "platform" {
			if err == nil {
				t.Fatal("platform failure was ignored")
			}
			assertMigrationCount(t, s, &db.TableUser{}, 0)
			assertMigrationCount(t, s, &db.TableGroup{}, 0)
		} else {
			if err != nil || !report.Applied || report.GrantsApplied || report.Error == "" {
				t.Fatalf("partial migration %v %+v", err, report)
			}
			for _, item := range report.Items {
				if item.Stage == "kubernetes" {
					t.Fatal("rolled back writes in successful report")
				}
			}
			assertMigrationCount(t, s, &db.TableUser{}, 1)
			assertMigrationCount(t, s, &db.TableUserGroup{}, 1)
		}
		assertMigrationCount(t, s, &db.TableRole{}, 0)
		assertMigrationCount(t, s, &db.TableGroupRole{}, 0)
	}
}

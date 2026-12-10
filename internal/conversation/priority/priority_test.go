package priority

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func TestPrioritySLAMapping(t *testing.T) {
	db := testutil.NewDB(t, "priority_sla_mapping")
	lo := logf.New(logf.Opts{})
	lang := testutil.NewI18n(t)
	m, err := New(Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}

	priorities, err := m.GetAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(priorities) != 4 {
		t.Fatalf("priorities = %d, want 4", len(priorities))
	}
	if last := priorities[len(priorities)-1]; last.Name != "Urgent" {
		t.Fatalf("highest priority = %q, want Urgent", last.Name)
	}

	byName, found, err := m.GetByName("high")
	if err != nil {
		t.Fatal(err)
	}
	if !found || byName.Name != "High" {
		t.Fatalf("GetByName(high) = (%q, %v), want (High, true)", byName.Name, found)
	}

	if _, found, err := m.GetByName("does-not-exist"); err != nil || found {
		t.Fatalf("GetByName(missing) = (%v, %v), want (false, nil)", found, err)
	}

	var slaID int
	if err := db.Get(&slaID, `INSERT INTO sla_policies (name, first_response_time, resolution_time)
		VALUES ('Test SLA', '1h', '4h') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	if err := m.SetSLAPolicy(byName.ID, null.IntFrom(slaID)); err != nil {
		t.Fatal(err)
	}

	updated, err := m.Get(byName.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.SLAPolicyID.Valid || updated.SLAPolicyID.Int != slaID {
		t.Fatalf("sla_policy_id = %v, want %d", updated.SLAPolicyID, slaID)
	}
	if !updated.SLAPolicyName.Valid || updated.SLAPolicyName.String != "Test SLA" {
		t.Fatalf("sla_policy_name = %v, want Test SLA", updated.SLAPolicyName)
	}

	if err := m.SetSLAPolicy(byName.ID, null.Int{}); err != nil {
		t.Fatal(err)
	}
	cleared, err := m.Get(byName.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.SLAPolicyID.Valid || cleared.SLAPolicyName.Valid {
		t.Fatalf("mapping was not cleared: %+v", cleared)
	}
}

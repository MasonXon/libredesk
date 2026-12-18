package main

import (
	"bytes"
	"mime/multipart"
	"strconv"
	"testing"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/importer"
	"github.com/abhinavxd/libredesk/internal/team"
	"github.com/jmoiron/sqlx"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func insertAgentWithRole(t *testing.T, db *sqlx.DB, email, roleName string) int {
	t.Helper()
	var agentID, roleID int
	if err := db.Get(&agentID, `INSERT INTO users (type, email, first_name) VALUES ('agent', $1, 'Agent') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&roleID, `SELECT id FROM roles WHERE name = $1`, roleName); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, agentID, roleID); err != nil {
		t.Fatal(err)
	}
	return agentID
}

func importAgentsRequest(t *testing.T, app *App, actorID int, rows string) *fastglue.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", "agents.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("first_name,last_name,email,roles\n" + rows)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := newCreateRequest(app, "POST", testAppBaseURL+"/api/v1/agents/import")
	r.RequestCtx.Request.Header.SetContentType(w.FormDataContentType())
	r.RequestCtx.Request.SetBody(buf.Bytes())
	r.RequestCtx.SetUserValue("user", amodels.User{ID: actorID})
	return r
}

func waitForAgentImport(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		status, err := app.importer.GetStatus("agents")
		if err != nil {
			t.Fatal(err)
		}
		if !status.Running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("agent import did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestEnsureRoleGrantAllowedTrustsAdminAndSystem(t *testing.T) {
	app, db := newCreateTestApp(t, "role_grant_admin_bypass")
	if _, err := db.Exec(`UPDATE roles SET permissions = array_remove(permissions, 'view:manage') WHERE name = 'Admin'`); err != nil {
		t.Fatal(err)
	}

	adminID := insertAgentWithRole(t, db, "admin-bypass@example.com", "Admin")
	if err := ensureRoleGrantAllowed(app, adminID, []string{"Agent"}); err != nil {
		t.Fatalf("Admin should be allowed to grant Agent: %v", err)
	}

	systemID := insertAgentWithRole(t, db, "System", "Admin")
	if err := ensureRoleGrantAllowed(app, systemID, []string{"Agent"}); err != nil {
		t.Fatalf("System should be allowed to grant Agent: %v", err)
	}
}

func TestAgentImportEnforcesActorRoleGrants(t *testing.T) {
	app, db := newCreateTestApp(t, "agent_import_role_grant")
	teams, err := team.New(team.Opts{DB: db, Lo: app.lo, I18n: app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	app.team = teams
	app.importer = importer.New(importer.Opts{Lo: app.lo, I18n: app.i18n})
	t.Cleanup(app.importer.Close)

	if _, err := db.Exec(`INSERT INTO roles (name, description, permissions) VALUES ('UserManager', 'limited', '{users:manage}')`); err != nil {
		t.Fatal(err)
	}
	limitedID := insertAgentWithRole(t, db, "limited-import@example.com", "UserManager")
	adminID := insertAgentWithRole(t, db, "admin-import@example.com", "Admin")

	r := importAgentsRequest(t, app, limitedID, "Eve,Admin,eve@example.com,Admin\nBob,Agent,bob@example.com,Agent\n")
	if err := handleImportAgents(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	waitForAgentImport(t, app)

	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE email IN ('eve@example.com', 'bob@example.com')`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("restricted actor imported %d agents with higher-privilege roles", count)
	}

	r = importAgentsRequest(t, app, adminID, "Ada,Admin,ada-import@example.com,Admin\n")
	if err := handleImportAgents(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	waitForAgentImport(t, app)

	var importedID int
	if err := db.Get(&importedID, `SELECT id FROM users WHERE email = 'ada-import@example.com'`); err != nil {
		t.Fatal(err)
	}
	var hasAdminRole bool
	if err := db.Get(&hasAdminRole, `
		SELECT EXISTS(
			SELECT 1 FROM user_roles ur
			JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = $1 AND r.name = 'Admin'
		)`, importedID); err != nil {
		t.Fatal(err)
	}
	if !hasAdminRole {
		t.Fatal("admin actor import did not assign the requested Admin role")
	}
}

func TestAPIKeyHandlersEnforceActorRoleGrants(t *testing.T) {
	app, db := newCreateTestApp(t, "api_key_role_grant")
	if _, err := db.Exec(`INSERT INTO roles (name, description, permissions) VALUES ('UserManager', 'limited', '{users:manage}')`); err != nil {
		t.Fatal(err)
	}
	limitedID := insertAgentWithRole(t, db, "limited-apikey@example.com", "UserManager")
	adminID := insertAgentWithRole(t, db, "admin-apikey@example.com", "Admin")
	agentID := insertAgentWithRole(t, db, "agent-apikey@example.com", "Agent")

	generate := func(actorID, targetID int) *fastglue.Request {
		t.Helper()
		r := newCreateRequest(app, "POST", testAppBaseURL+"/api/v1/agents/"+strconv.Itoa(targetID)+"/api-key")
		r.RequestCtx.SetUserValue("user", amodels.User{ID: actorID})
		r.RequestCtx.SetUserValue("id", strconv.Itoa(targetID))
		if err := handleGenerateAPIKey(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	revoke := func(actorID, targetID int) *fastglue.Request {
		t.Helper()
		r := newCreateRequest(app, "DELETE", testAppBaseURL+"/api/v1/agents/"+strconv.Itoa(targetID)+"/api-key")
		r.RequestCtx.SetUserValue("user", amodels.User{ID: actorID})
		r.RequestCtx.SetUserValue("id", strconv.Itoa(targetID))
		if err := handleRevokeAPIKey(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	apiKeyOf := func(id int) string {
		t.Helper()
		var key string
		if err := db.Get(&key, `SELECT COALESCE(api_key, '') FROM users WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		return key
	}

	requireStatus(t, generate(limitedID, adminID), fasthttp.StatusForbidden)
	if key := apiKeyOf(adminID); key != "" {
		t.Fatalf("restricted actor issued an API key for an Admin: %q", key)
	}

	if _, err := db.Exec(`UPDATE users SET api_key = 'admin-key', api_secret = 'admin-secret' WHERE id = $1`, adminID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, revoke(limitedID, adminID), fasthttp.StatusForbidden)
	if key := apiKeyOf(adminID); key != "admin-key" {
		t.Fatalf("restricted actor revoked an Admin API key: %q", key)
	}

	requireStatus(t, generate(adminID, agentID), fasthttp.StatusOK)
	if key := apiKeyOf(agentID); key == "" {
		t.Fatal("Admin actor could not generate a key for an Agent")
	}
	requireStatus(t, revoke(adminID, agentID), fasthttp.StatusOK)
	if key := apiKeyOf(agentID); key != "" {
		t.Fatalf("Admin actor revoked an Agent key, still stored: %q", key)
	}
}

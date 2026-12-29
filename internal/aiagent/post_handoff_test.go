package aiagent

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/automation"
	"github.com/abhinavxd/libredesk/internal/conversation"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/media"
	"github.com/abhinavxd/libredesk/internal/team"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	"github.com/abhinavxd/libredesk/internal/webhook"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func createTestAssistant(t *testing.T, m *Manager, a models.Assistant) models.Assistant {
	t.Helper()
	created, err := m.CreateAssistant(a)
	if err != nil {
		t.Fatalf("CreateAssistant(%q): %v", a.Name, err)
	}
	return created
}

func newAIAgentTestManager(t *testing.T, name string) (*Manager, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, name)
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	m, err := New(Opts{DB: db, Lo: &lo, I18n: testutil.NewI18n(t), QueueSize: 1}, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m, db
}

func TestPostHandoffAssistantValidation(t *testing.T) {
	m, _ := newAIAgentTestManager(t, "aiagent_post_handoff_validation")

	classifier := createTestAssistant(t, m, models.Assistant{Name: "Classifier", Type: models.AssistantTypeClassification})
	support := createTestAssistant(t, m, models.Assistant{Name: "Support", Type: models.AssistantTypeSupport})

	legacy := createTestAssistant(t, m, models.Assistant{Name: "Legacy", Type: models.AssistantTypeSupport})
	if legacy.PostHandoffAction != models.PostHandoffFallbackTeam || legacy.PostHandoffClassifierID.Valid {
		t.Fatalf("legacy defaults = %+v", legacy)
	}

	invalid := []struct {
		name string
		in   models.Assistant
		key  string
	}{
		{
			name: "classify without classifier",
			in:   models.Assistant{Name: "No classifier", Type: models.AssistantTypeSupport, PostHandoffAction: models.PostHandoffClassify},
			key:  "validation.postHandoffClassifierRequired",
		},
		{
			name: "classify with missing classifier",
			in:   models.Assistant{Name: "Missing classifier", Type: models.AssistantTypeSupport, PostHandoffAction: models.PostHandoffClassify, PostHandoffClassifierID: null.IntFrom(999999)},
			key:  "validation.postHandoffClassifierRequired",
		},
		{
			name: "classify with support assistant",
			in:   models.Assistant{Name: "Support classifier", Type: models.AssistantTypeSupport, PostHandoffAction: models.PostHandoffClassify, PostHandoffClassifierID: null.IntFrom(support.ID)},
			key:  "validation.postHandoffClassifierRequired",
		},
		{
			name: "invalid action",
			in:   models.Assistant{Name: "Invalid action", Type: models.AssistantTypeSupport, PostHandoffAction: "invalid"},
			key:  "validation.invalidValue",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			_, err := m.CreateAssistant(tc.in)
			if err == nil {
				t.Fatal("expected validation error")
			}
			apiErr, ok := err.(envelope.Error)
			if !ok || apiErr.ErrorType != envelope.InputError || apiErr.Message != m.i18n.T(tc.key) {
				t.Fatalf("error = %#v, want InputError %q", err, m.i18n.T(tc.key))
			}
		})
	}

	trimmed := createTestAssistant(t, m, models.Assistant{
		Name:                    "Trimmed action",
		Type:                    models.AssistantTypeSupport,
		PostHandoffAction:       " classify ",
		PostHandoffClassifierID: null.IntFrom(classifier.ID),
	})
	if trimmed.PostHandoffAction != models.PostHandoffClassify || int(trimmed.PostHandoffClassifierID.Int) != classifier.ID {
		t.Fatalf("trimmed post-handoff settings = %+v", trimmed)
	}

	configured := createTestAssistant(t, m, models.Assistant{
		Name:                    "Configured",
		Type:                    models.AssistantTypeSupport,
		PostHandoffAction:       models.PostHandoffClassify,
		PostHandoffClassifierID: null.IntFrom(classifier.ID),
	})
	stored, err := m.GetAssistantByUserID(configured.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PostHandoffAction != models.PostHandoffClassify || int(stored.PostHandoffClassifierID.Int) != classifier.ID {
		t.Fatalf("stored post-handoff settings = %+v", stored)
	}

	configured.PostHandoffAction = models.PostHandoffFallbackTeam
	configured.PostHandoffClassifierID = null.IntFrom(classifier.ID)
	updated, err := m.UpdateAssistant(configured.ID, configured)
	if err != nil {
		t.Fatal(err)
	}
	if updated.PostHandoffAction != models.PostHandoffFallbackTeam || updated.PostHandoffClassifierID.Valid {
		t.Fatalf("fallback_team did not clear classifier: %+v", updated)
	}

	configured.PostHandoffAction = models.PostHandoffClassify
	configured.PostHandoffClassifierID = null.IntFrom(classifier.ID)
	if _, err := m.UpdateAssistant(configured.ID, configured); err != nil {
		t.Fatal(err)
	}
	stored, err = m.GetAssistantByUserID(configured.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PostHandoffAction != models.PostHandoffClassify || int(stored.PostHandoffClassifierID.Int) != classifier.ID {
		t.Fatalf("updated post-handoff settings = %+v", stored)
	}

	other := createTestAssistant(t, m, models.Assistant{Name: "Other classifier", Type: models.AssistantTypeClassification})
	reset := createTestAssistant(t, m, models.Assistant{
		Name:                    "Reset classifier",
		Type:                    models.AssistantTypeClassification,
		PostHandoffAction:       models.PostHandoffClassify,
		PostHandoffClassifierID: null.IntFrom(other.ID),
	})
	if reset.PostHandoffAction != models.PostHandoffFallbackTeam || reset.PostHandoffClassifierID.Valid {
		t.Fatalf("classification create kept post-handoff settings: %+v", reset)
	}
	reset.PostHandoffAction = models.PostHandoffClassify
	reset.PostHandoffClassifierID = null.IntFrom(other.ID)
	updatedReset, err := m.UpdateAssistant(reset.ID, reset)
	if err != nil {
		t.Fatal(err)
	}
	if updatedReset.PostHandoffAction != models.PostHandoffFallbackTeam || updatedReset.PostHandoffClassifierID.Valid {
		t.Fatalf("classification update kept post-handoff settings: %+v", updatedReset)
	}

	selfRef, err := m.GetAssistant(classifier.ID)
	if err != nil {
		t.Fatal(err)
	}
	selfRef.Type = models.AssistantTypeSupport
	selfRef.PostHandoffAction = models.PostHandoffClassify
	selfRef.PostHandoffClassifierID = null.IntFrom(classifier.ID)
	_, err = m.UpdateAssistant(classifier.ID, selfRef)
	if err == nil {
		t.Fatal("self-referencing post-handoff classifier was accepted")
	}
	apiErr, ok := err.(envelope.Error)
	if !ok || apiErr.ErrorType != envelope.InputError {
		t.Fatalf("self-reference error = %#v, want InputError", err)
	}
	unchanged, err := m.GetAssistant(classifier.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Type != models.AssistantTypeClassification {
		t.Fatalf("self-reference update changed assistant type to %q", unchanged.Type)
	}
}

type postHandoffCall struct {
	conversationUUID string
	assistantID      int
}

type fakePostHandoffClassifier struct {
	calls  []postHandoffCall
	err    error
	onCall func()
}

func (f *fakePostHandoffClassifier) EnqueueAfterHandoff(conversationUUID string, assistantID int) error {
	f.calls = append(f.calls, postHandoffCall{conversationUUID: conversationUUID, assistantID: assistantID})
	if f.onCall != nil {
		f.onCall()
	}
	return f.err
}

func newHandoffTestEnv(t *testing.T, name string) (*Manager, *sqlx.DB, *conversation.Manager) {
	t.Helper()
	db := testutil.NewDB(t, name)
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	lang := testutil.NewI18n(t)
	inboxManager, err := inbox.New(&lo, db, lang, "secret")
	if err != nil {
		t.Fatal(err)
	}
	userManager, err := user.New(lang, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	mediaManager, err := media.New(media.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	webhookManager, err := webhook.New(webhook.Opts{DB: db, Lo: &lo, I18n: lang, QueueSize: 1, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	teamManager, err := team.New(team.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	automationEngine, err := automation.New(automation.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	convo, err := conversation.New(
		ws.NewHub(&lo, nil), lang,
		nil, nil, nil,
		inboxManager, userManager, teamManager, mediaManager,
		nil, nil, automationEngine, nil,
		webhookManager, nil,
		conversation.Opts{DB: db, Lo: &lo},
	)
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Opts{DB: db, Lo: &lo, I18n: lang, QueueSize: 1, MaxSteps: 1, MaxHistoryMessages: 10},
		nil, convo, inboxManager, mediaManager, nil, userManager, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return m, db, convo
}

func insertHandoffTeam(t *testing.T, db *sqlx.DB, name string) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `INSERT INTO teams (name, conversation_assignment_type) VALUES ($1, 'Manual') RETURNING id`, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertHandoffAssistant(t *testing.T, db *sqlx.DB, name, assistantType string, fallbackTeamID int, action string, classifierID int) int {
	t.Helper()
	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ('ai_assistant', $1, '', true) RETURNING id`, name); err != nil {
		t.Fatal(err)
	}
	var teamID, classifier any
	if fallbackTeamID > 0 {
		teamID = fallbackTeamID
	}
	if classifierID > 0 {
		classifier = classifierID
	}
	var id int
	if err := db.Get(&id, `INSERT INTO ai_assistants (user_id, type, fallback_team_id, post_handoff_action, post_handoff_classifier_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, userID, assistantType, teamID, action, classifier); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertHandoffConversation(t *testing.T, db *sqlx.DB, assignedUserID int, statusCategory string) (int, string) {
	t.Helper()
	var contactID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (channel, name) VALUES ('email', 'Support') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var convID int
	var uuid string
	var assignee any
	if assignedUserID > 0 {
		assignee = assignedUserID
	}
	if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, assigned_user_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE category = $3 LIMIT 1), $4)
		RETURNING id, uuid`, contactID, inboxID, statusCategory, assignee).Scan(&convID, &uuid); err != nil {
		t.Fatal(err)
	}
	return convID, uuid
}

func readHandoffAssignee(t *testing.T, db *sqlx.DB, convID int) (null.Int, null.Int) {
	t.Helper()
	var assigned struct {
		TeamID null.Int `db:"assigned_team_id"`
		UserID null.Int `db:"assigned_user_id"`
	}
	if err := db.Get(&assigned, `SELECT assigned_team_id, assigned_user_id FROM conversations WHERE id = $1`, convID); err != nil {
		t.Fatal(err)
	}
	return assigned.TeamID, assigned.UserID
}

func TestHandoffEnqueuesConfiguredClassifier(t *testing.T) {
	m, db, convo := newHandoffTestEnv(t, "aiagent_handoff_classify")
	fallbackTeamID := insertHandoffTeam(t, db, "Fallback")
	classifierID := insertHandoffAssistant(t, db, "Classifier", models.AssistantTypeClassification, 0, models.PostHandoffFallbackTeam, 0)
	supportID := insertHandoffAssistant(t, db, "Support", models.AssistantTypeSupport, fallbackTeamID, models.PostHandoffClassify, classifierID)
	support, err := m.GetAssistant(supportID)
	if err != nil {
		t.Fatal(err)
	}
	convID, convUUID := insertHandoffConversation(t, db, support.UserID, "open")
	conv, err := convo.GetConversation(convID, "", "")
	if err != nil {
		t.Fatal(err)
	}

	var enqueueTeamID null.Int
	var enqueueUserID null.Int
	fake := &fakePostHandoffClassifier{onCall: func() {
		enqueueTeamID, enqueueUserID = readHandoffAssignee(t, db, convID)
	}}
	m.SetClassifier(fake)
	m.handoff(conv, support, "needs a human")

	teamID, userID := readHandoffAssignee(t, db, convID)
	if !teamID.Valid || int(teamID.Int) != fallbackTeamID {
		t.Fatalf("assigned_team_id = %+v, want %d", teamID, fallbackTeamID)
	}
	if userID.Valid {
		t.Fatalf("assigned_user_id = %+v, want cleared", userID)
	}
	if len(fake.calls) != 1 || fake.calls[0].conversationUUID != convUUID || fake.calls[0].assistantID != classifierID {
		t.Fatalf("classifier calls = %+v, want one call for %s/%d", fake.calls, convUUID, classifierID)
	}
	if !enqueueTeamID.Valid || int(enqueueTeamID.Int) != fallbackTeamID || enqueueUserID.Valid {
		t.Fatalf("at enqueue time team=%+v user=%+v, want fallback team %d and no assignee", enqueueTeamID, enqueueUserID, fallbackTeamID)
	}
	var events int
	if err := db.Get(&events, `SELECT COUNT(*) FROM ai_agent_events WHERE assistant_id = $1 AND conversation_id = $2 AND type = 'handoff'`, supportID, convID); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("handoff events = %d, want 1", events)
	}
}

func TestHandoffSkipsClassifierWithoutClassifyAction(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action string
		clear  bool
	}{
		{name: "fallback_team", action: models.PostHandoffFallbackTeam},
		{name: "legacy empty action", action: models.PostHandoffFallbackTeam, clear: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, convo := newHandoffTestEnv(t, "aiagent_handoff_"+strings.ReplaceAll(tc.name, " ", "_"))
			fallbackTeamID := insertHandoffTeam(t, db, "Fallback")
			classifierID := insertHandoffAssistant(t, db, "Classifier", models.AssistantTypeClassification, 0, models.PostHandoffFallbackTeam, 0)
			supportID := insertHandoffAssistant(t, db, "Support", models.AssistantTypeSupport, fallbackTeamID, tc.action, classifierID)
			support, err := m.GetAssistant(supportID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.clear {
				support.PostHandoffAction = ""
			}
			convID, _ := insertHandoffConversation(t, db, support.UserID, "open")
			conv, err := convo.GetConversation(convID, "", "")
			if err != nil {
				t.Fatal(err)
			}

			fake := &fakePostHandoffClassifier{}
			m.SetClassifier(fake)
			m.handoff(conv, support, "needs a human")

			teamID, userID := readHandoffAssignee(t, db, convID)
			if !teamID.Valid || int(teamID.Int) != fallbackTeamID {
				t.Fatalf("assigned_team_id = %+v, want %d", teamID, fallbackTeamID)
			}
			if userID.Valid {
				t.Fatalf("assigned_user_id = %+v, want cleared", userID)
			}
			if len(fake.calls) != 0 {
				t.Fatalf("classifier calls = %+v, want none", fake.calls)
			}
		})
	}
}

func TestHandoffWithoutFallbackTeamStillEnqueues(t *testing.T) {
	m, db, convo := newHandoffTestEnv(t, "aiagent_handoff_no_fallback")
	classifierID := insertHandoffAssistant(t, db, "Classifier", models.AssistantTypeClassification, 0, models.PostHandoffFallbackTeam, 0)
	supportID := insertHandoffAssistant(t, db, "Support", models.AssistantTypeSupport, 0, models.PostHandoffClassify, classifierID)
	support, err := m.GetAssistant(supportID)
	if err != nil {
		t.Fatal(err)
	}
	convID, convUUID := insertHandoffConversation(t, db, support.UserID, "open")
	conv, err := convo.GetConversation(convID, "", "")
	if err != nil {
		t.Fatal(err)
	}

	fake := &fakePostHandoffClassifier{}
	m.SetClassifier(fake)
	m.handoff(conv, support, "needs a human")

	teamID, userID := readHandoffAssignee(t, db, convID)
	if teamID.Valid {
		t.Fatalf("assigned_team_id = %+v, want unchanged", teamID)
	}
	if userID.Valid {
		t.Fatalf("assigned_user_id = %+v, want cleared", userID)
	}
	if len(fake.calls) != 1 || fake.calls[0].conversationUUID != convUUID || fake.calls[0].assistantID != classifierID {
		t.Fatalf("classifier calls = %+v, want one call for %s/%d", fake.calls, convUUID, classifierID)
	}
}

func TestHandoffEnqueueErrorKeepsFallbackTeam(t *testing.T) {
	m, db, convo := newHandoffTestEnv(t, "aiagent_handoff_enqueue_error")
	fallbackTeamID := insertHandoffTeam(t, db, "Fallback")
	classifierID := insertHandoffAssistant(t, db, "Classifier", models.AssistantTypeClassification, 0, models.PostHandoffFallbackTeam, 0)
	supportID := insertHandoffAssistant(t, db, "Support", models.AssistantTypeSupport, fallbackTeamID, models.PostHandoffClassify, classifierID)
	support, err := m.GetAssistant(supportID)
	if err != nil {
		t.Fatal(err)
	}
	convID, convUUID := insertHandoffConversation(t, db, support.UserID, "open")
	conv, err := convo.GetConversation(convID, "", "")
	if err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	capture := logf.New(logf.Opts{Writer: &logs})
	m.lo = &capture
	fake := &fakePostHandoffClassifier{err: errors.New("queue unavailable")}
	m.SetClassifier(fake)
	m.handoff(conv, support, "needs a human")

	teamID, userID := readHandoffAssignee(t, db, convID)
	if !teamID.Valid || int(teamID.Int) != fallbackTeamID {
		t.Fatalf("assigned_team_id = %+v, want %d", teamID, fallbackTeamID)
	}
	if userID.Valid {
		t.Fatalf("assigned_user_id = %+v, want cleared", userID)
	}
	if len(fake.calls) != 1 || fake.calls[0].conversationUUID != convUUID {
		t.Fatalf("classifier calls = %+v, want one call", fake.calls)
	}
	if !strings.Contains(logs.String(), "error enqueueing post-handoff classification") {
		t.Fatalf("enqueue error was not logged: %s", logs.String())
	}
}

func TestClassifyAfterHandoffSkipsAssignedOrClosedConversation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		assignee string
		status   string
	}{
		{name: "assistant still assigned", assignee: "assistant", status: "open"},
		{name: "human already assigned", assignee: "human", status: "open"},
		{name: "waiting", status: "waiting"},
		{name: "resolved", status: "resolved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, convo := newHandoffTestEnv(t, "aiagent_handoff_skip_"+strings.ReplaceAll(tc.name, " ", "_"))
			fallbackTeamID := insertHandoffTeam(t, db, "Fallback")
			classifierID := insertHandoffAssistant(t, db, "Classifier", models.AssistantTypeClassification, 0, models.PostHandoffFallbackTeam, 0)
			supportID := insertHandoffAssistant(t, db, "Support", models.AssistantTypeSupport, fallbackTeamID, models.PostHandoffClassify, classifierID)
			support, err := m.GetAssistant(supportID)
			if err != nil {
				t.Fatal(err)
			}
			assignedUserID := 0
			switch tc.assignee {
			case "assistant":
				assignedUserID = support.UserID
			case "human":
				if err := db.Get(&assignedUserID, `INSERT INTO users (type, first_name, last_name) VALUES ('agent', 'Human', '') RETURNING id`); err != nil {
					t.Fatal(err)
				}
			}
			convID, _ := insertHandoffConversation(t, db, assignedUserID, tc.status)
			conv, err := convo.GetConversation(convID, "", "")
			if err != nil {
				t.Fatal(err)
			}

			fake := &fakePostHandoffClassifier{}
			m.SetClassifier(fake)
			m.classifyAfterHandoff(conv, support)

			if len(fake.calls) != 0 {
				t.Fatalf("classifier calls = %+v, want none", fake.calls)
			}
		})
	}
}

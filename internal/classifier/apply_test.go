package classifier

import (
	"errors"
	"strings"
	"testing"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

type recordingConversationStore struct {
	ConversationStore
	calls           []string
	teamAssigneeIDs []int
	userAssigneeIDs []int
	userAssigneeErr error
	notes           []string
}

type systemUserStore struct{ UserStore }

func (s *recordingConversationStore) UpdateConversationTeamAssignee(_ string, teamID int, _ umodels.User) error {
	s.calls = append(s.calls, "team")
	s.teamAssigneeIDs = append(s.teamAssigneeIDs, teamID)
	return nil
}

func (s *recordingConversationStore) UpdateConversationUserAssignee(_ string, assigneeID int, _ umodels.User) error {
	s.calls = append(s.calls, "user")
	s.userAssigneeIDs = append(s.userAssigneeIDs, assigneeID)
	return s.userAssigneeErr
}

func (s *recordingConversationStore) UpdateConversationCustomAttributes(string, map[string]any) error {
	return nil
}

func (s *recordingConversationStore) SetConversationTags(string, string, []string, umodels.User) error {
	return nil
}

func (s *recordingConversationStore) SendPrivateNote(_ []mmodels.Media, _ int, _ string, content string, _ []cmodels.MentionInput) (cmodels.Message, error) {
	s.notes = append(s.notes, content)
	return cmodels.Message{}, nil
}

func (systemUserStore) GetSystemUser() (umodels.User, error) {
	return umodels.User{ID: 1}, nil
}

// The reason is model output derived from customer content and ends up in note
// HTML, so it must be escaped even though the web UI also sanitises notes.
func TestReasonSuffixEscapesNoteHTML(t *testing.T) {
	got := reasonSuffix(`<img src=x onerror="alert(1)">`)
	if strings.Contains(got, "<img") {
		t.Fatalf("reason HTML was not escaped: %q", got)
	}
	if !strings.Contains(got, "&lt;img") {
		t.Fatalf("escaped reason is missing: %q", got)
	}
}

func TestReasonSuffixTrimsAndBoundsReason(t *testing.T) {
	if got := reasonSuffix("   "); got != "" {
		t.Fatalf("blank reason produced %q", got)
	}

	got := reasonSuffix(strings.Repeat("啊", maxNoteReasonRunes+100))
	if !strings.HasSuffix(got, "…") {
		t.Fatal("a long reason is not truncated")
	}
	// The unchanged prefix plus the truncated reason plus the ellipsis.
	if limit := maxNoteReasonRunes + len([]rune("\n理由：")) + 1; len([]rune(got)) > limit {
		t.Fatalf("reason suffix has %d runes, want at most %d", len([]rune(got)), limit)
	}
}

func TestRoutingSummaryDistinguishesSupportAssistants(t *testing.T) {
	workspace := promptContext{
		teams: []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{
			{ID: 9, Name: "Asha", UserType: umodels.UserTypeAgent},
			{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant},
		},
	}

	if got := routingSummary(workspace, Result{TeamID: 3, AssigneeID: 12}, nil); got != "团队 Billing；客服助手 Helper" {
		t.Fatalf("support assistant summary = %q", got)
	}
	if got := routingSummary(workspace, Result{AssigneeID: 9}, nil); got != "客服 Asha" {
		t.Fatalf("human agent summary = %q", got)
	}
}

func TestApplyAssignsSupportAssistantAfterTeam(t *testing.T) {
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	store := &recordingConversationStore{}
	m := &Manager{convo: store, users: systemUserStore{}, lo: &lo}
	assistant := amodels.Assistant{Type: amodels.AssistantTypeClassification, Enabled: true}
	workspace := promptContext{
		teams:  []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant}},
	}
	conv := cmodels.Conversation{UUID: "conv-uuid"}

	if err := m.apply(assistant, conv, workspace, Result{TeamID: 3, AssigneeID: 12, Confidence: 0.9}, 10); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if strings.Join(store.calls, ",") != "team,user" {
		t.Fatalf("assignment calls = %v, want team before user", store.calls)
	}
	if len(store.teamAssigneeIDs) != 1 || store.teamAssigneeIDs[0] != 3 {
		t.Fatalf("team assignee ids = %v, want [3]", store.teamAssigneeIDs)
	}
	if len(store.userAssigneeIDs) != 1 || store.userAssigneeIDs[0] != 12 {
		t.Fatalf("user assignee ids = %v, want support assistant user id 12", store.userAssigneeIDs)
	}
}

func TestApplyKeepsExistingAssigneeWithoutOverwrite(t *testing.T) {
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	store := &recordingConversationStore{}
	m := &Manager{convo: store, users: systemUserStore{}, lo: &lo}
	assistant := amodels.Assistant{Type: amodels.AssistantTypeClassification, Enabled: true}
	workspace := promptContext{
		teams:  []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant}},
	}
	conv := cmodels.Conversation{
		UUID:           "conv-uuid",
		AssignedUserID: null.IntFrom(9),
		AssignedTeamID: null.IntFrom(3),
	}

	if err := m.apply(assistant, conv, workspace, Result{TeamID: 3, AssigneeID: 12, Confidence: 0.9}, 10); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(store.userAssigneeIDs) != 0 {
		t.Fatalf("user assignee ids = %v, want the existing assignee kept", store.userAssigneeIDs)
	}
}

func TestApplyOverwritesExistingAssigneeWhenConfigured(t *testing.T) {
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	store := &recordingConversationStore{}
	m := &Manager{convo: store, users: systemUserStore{}, lo: &lo}
	assistant := amodels.Assistant{Type: amodels.AssistantTypeClassification, Enabled: true, OverwriteExisting: true}
	workspace := promptContext{
		teams:  []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant}},
	}
	conv := cmodels.Conversation{
		UUID:           "conv-uuid",
		AssignedUserID: null.IntFrom(9),
		AssignedTeamID: null.IntFrom(3),
	}

	if err := m.apply(assistant, conv, workspace, Result{TeamID: 3, AssigneeID: 12, Confidence: 0.9}, 10); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(store.userAssigneeIDs) != 1 || store.userAssigneeIDs[0] != 12 {
		t.Fatalf("user assignee ids = %v, want the support assistant user id 12", store.userAssigneeIDs)
	}
	if len(store.notes) != 1 || !strings.Contains(store.notes[0], "客服助手 Helper") {
		t.Fatalf("notes = %v, want the support assistant recorded", store.notes)
	}
}

func TestApplyContinuesWhenUserAssigneeFails(t *testing.T) {
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	store := &recordingConversationStore{userAssigneeErr: errors.New("assistant disabled")}
	m := &Manager{convo: store, users: systemUserStore{}, lo: &lo}
	assistant := amodels.Assistant{Type: amodels.AssistantTypeClassification, Enabled: true}
	workspace := promptContext{
		teams:  []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant}},
	}
	conv := cmodels.Conversation{UUID: "conv-uuid"}

	if err := m.apply(assistant, conv, workspace, Result{TeamID: 3, AssigneeID: 12, Confidence: 0.9}, 10); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if strings.Join(store.calls, ",") != "team,user" {
		t.Fatalf("assignment calls = %v, want both the team and failed user attempts", store.calls)
	}
	if len(store.notes) != 1 || !strings.Contains(store.notes[0], "团队 Billing") {
		t.Fatalf("notes = %v, want the rest of the routing recorded", store.notes)
	}
	if strings.Contains(store.notes[0], "客服") {
		t.Fatalf("note = %q, want no assignee after the failed assignment", store.notes[0])
	}
}

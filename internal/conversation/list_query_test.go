package conversation

import (
	"io"
	"testing"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx/types"
	"github.com/zerodha/logf"
)

type timezoneSettingsStore struct{ settingsStore }

func (timezoneSettingsStore) Get(string) (types.JSONText, error) {
	return types.JSONText(`"UTC"`), nil
}

func TestGetConversationsRejectsInvalidOrderBy(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mgr := &Manager{
		lo:            &lo,
		i18n:          testutil.NewI18n(t),
		settingsStore: timezoneSettingsStore{},
		q: queries{
			GetConversations:         "SELECT * FROM conversations WHERE 1=1",
			GetConversationsPageBase: "SELECT * FROM conversations WHERE 1=1 %s %s",
		},
	}

	_, err := mgr.GetConversations(1, 1, nil, []string{models.AllConversations}, "DESC", "conversations.not_a_column", "", 1, 30)
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != mgr.i18n.T("globals.messages.badRequest") {
		t.Fatalf("error = %#v, want InputError badRequest", err)
	}
}

func TestGetConversationsRejectsInvalidTagFilter(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mgr := &Manager{
		lo:            &lo,
		i18n:          testutil.NewI18n(t),
		settingsStore: timezoneSettingsStore{},
		q: queries{
			GetConversations:         "SELECT * FROM conversations WHERE 1=1",
			GetConversationsPageBase: "SELECT * FROM conversations WHERE 1=1 %s %s",
		},
	}

	filters := `[{"model":"conversations","field":"tags","operator":"wat","value":"1"}]`
	_, err := mgr.GetConversations(1, 1, nil, []string{models.AllConversations}, "DESC", "conversations.created_at", filters, 1, 30)
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != mgr.i18n.T("globals.messages.badRequest") {
		t.Fatalf("error = %#v, want InputError badRequest", err)
	}
}

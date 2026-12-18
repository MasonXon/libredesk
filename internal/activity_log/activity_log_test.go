package activitylog

import (
	"io"
	"testing"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

func TestGetAllRejectsInvalidOrderBy(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mgr := &Manager{
		lo:   &lo,
		i18n: testutil.NewI18n(t),
		q: queries{
			GetAllActivities: "SELECT * FROM activity_logs WHERE 1=1",
		},
	}

	_, err := mgr.GetAll("DESC", "activity_logs.not_a_column", "", 1, 30, "")
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.InputError || envErr.Message != mgr.i18n.T("globals.messages.badRequest") {
		t.Fatalf("error = %#v, want InputError badRequest", err)
	}
}

package user

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestTOTPLifecycle(t *testing.T) {
	manager, db := newTestManager(t)
	var agentID int
	if err := db.Get(&agentID, `
		INSERT INTO users (type, first_name, last_name, email)
		VALUES ('agent', 'Tess', '', 'totp@example.com')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}

	setup, err := manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || setup.URI == "" || setup.QRCode == "" {
		t.Fatalf("incomplete setup payload: %+v", setup)
	}
	setup, err = manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com")
	if err != nil {
		t.Fatalf("re-running setup before enabling failed: %v", err)
	}

	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	codes, err := manager.EnableTOTP(agentID, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != totpRecoveryCodeCount {
		t.Fatalf("recovery codes = %d, want %d", len(codes), totpRecoveryCodeCount)
	}

	enabled, err := manager.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled.TOTPEnabled {
		t.Fatal("2FA still disabled after enable")
	}
	if _, err := manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com"); err != ErrTOTPAlreadyEnabled {
		t.Fatalf("setup while enabled = %v, want ErrTOTPAlreadyEnabled", err)
	}

	if err := manager.VerifyTOTP(enabled, code); err != nil {
		t.Fatalf("current dynamic code rejected: %v", err)
	}
	if err := manager.VerifyTOTP(enabled, codes[0]); err != nil {
		t.Fatalf("recovery code rejected: %v", err)
	}
	if err := manager.VerifyTOTP(enabled, codes[0]); err != ErrInvalidTOTPCode {
		t.Fatalf("reused recovery code = %v, want ErrInvalidTOTPCode", err)
	}
	if err := manager.VerifyTOTP(enabled, "000000"); err != ErrInvalidTOTPCode {
		t.Fatalf("wrong code = %v, want ErrInvalidTOTPCode", err)
	}

	if err := manager.DisableTOTP(agentID, "000000"); err != ErrInvalidTOTPCode {
		t.Fatalf("disable with wrong code = %v, want ErrInvalidTOTPCode", err)
	}
	code, err = totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.DisableTOTP(agentID, code); err != nil {
		t.Fatal(err)
	}
	disabled, err := manager.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if disabled.TOTPEnabled || disabled.TOTPSecret.Valid {
		t.Fatal("2FA state survived disable")
	}
	if err := manager.VerifyTOTP(disabled, ""); err != nil {
		t.Fatalf("disabled account still requires a code: %v", err)
	}
}

func TestTOTPEnableRejectsWrongCode(t *testing.T) {
	manager, db := newTestManager(t)
	var agentID int
	if err := db.Get(&agentID, `
		INSERT INTO users (type, first_name, last_name, email)
		VALUES ('agent', 'Tess', '', 'totp-wrong@example.com')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SetupTOTP(agentID, "LibreDesk", "totp-wrong@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, "000000"); err != ErrInvalidTOTPCode {
		t.Fatalf("enable with wrong code = %v, want ErrInvalidTOTPCode", err)
	}
	agent, err := manager.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if agent.TOTPEnabled {
		t.Fatal("2FA enabled by a wrong code")
	}
}

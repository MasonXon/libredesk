package user

import (
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/crypto"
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
	var storedSecret string
	if err := db.Get(&storedSecret, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if !crypto.IsEncrypted(storedSecret) || strings.Contains(storedSecret, setup.Secret) {
		t.Fatalf("stored totp secret = %q, want encrypted value", storedSecret)
	}
	if decrypted, err := crypto.Decrypt(storedSecret, testEncryptionKey); err != nil || decrypted != setup.Secret {
		t.Fatalf("stored totp secret decrypted = %q, err = %v", decrypted, err)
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
		t.Fatalf("disabled account VerifyTOTP = %v, want nil", err)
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

func TestTOTPReadsLegacyPlaintextSecret(t *testing.T) {
	manager, db := newTestManager(t)
	var agentID int
	if err := db.Get(&agentID, `
		INSERT INTO users (type, first_name, last_name, email)
		VALUES ('agent', 'Legacy', '', 'totp-legacy@example.com')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	secret := "JBSWY3DPEHPK3PXP"
	if _, err := db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, secret, agentID); err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, code); err != nil {
		t.Fatalf("enabling legacy plaintext secret: %v", err)
	}
	agent, err := manager.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.VerifyTOTP(agent, code); err != nil {
		t.Fatalf("verifying legacy plaintext secret: %v", err)
	}
}

func TestTOTPRejectsUndecryptableSecret(t *testing.T) {
	manager, db := newTestManager(t)
	var agentID int
	if err := db.Get(&agentID, `
		INSERT INTO users (type, first_name, last_name, email)
		VALUES ('agent', 'Broken', '', 'totp-broken@example.com')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, crypto.EncryptedPrefix+"not-ciphertext", agentID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, "000000"); err != ErrInvalidTOTPCode {
		t.Fatalf("EnableTOTP error = %v, want ErrInvalidTOTPCode", err)
	}
	if _, err := db.Exec(`UPDATE users SET totp_enabled = true WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	agent, err := manager.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.VerifyTOTP(agent, "000000"); err != ErrInvalidTOTPCode {
		t.Fatalf("VerifyTOTP error = %v, want ErrInvalidTOTPCode", err)
	}
}

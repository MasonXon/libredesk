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

	setup, err := manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com", false)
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
	reused, err := manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com", false)
	if err != nil {
		t.Fatalf("re-running setup before enabling failed: %v", err)
	}
	if reused != setup {
		t.Fatalf("re-running setup = %+v, want the same pending setup %+v", reused, setup)
	}

	code, err := totp.GenerateCode(reused.Secret, time.Now())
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
	if _, err := manager.SetupTOTP(agentID, "LibreDesk", "totp@example.com", false); err != ErrTOTPAlreadyEnabled {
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
	if _, err := manager.SetupTOTP(agentID, "LibreDesk", "totp-wrong@example.com", false); err != nil {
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

func createTOTPAgent(t *testing.T, manager *Manager, email string) int {
	t.Helper()
	var id int
	if err := manager.db.Get(&id, `
		INSERT INTO users (type, first_name, last_name, email)
		VALUES ('agent', 'Test', '', $1)
		RETURNING id
	`, email); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTOTPSetupReusesPendingSecret(t *testing.T) {
	manager, db := newTestManager(t)
	email := "totp-reuse@example.com"
	agentID := createTOTPAgent(t, manager, email)

	first, err := manager.SetupTOTP(agentID, "LibreDesk", email, false)
	if err != nil {
		t.Fatal(err)
	}
	var storedBefore string
	if err := db.Get(&storedBefore, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	var updatedBefore time.Time
	if err := db.Get(&updatedBefore, `SELECT updated_at FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}

	second, err := manager.SetupTOTP(agentID, "LibreDesk", email, false)
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Fatalf("second setup = %+v, want %+v", second, first)
	}
	var storedAfter string
	if err := db.Get(&storedAfter, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if storedAfter != storedBefore {
		t.Fatalf("stored totp secret changed on reuse: %q -> %q", storedBefore, storedAfter)
	}
	var updatedAfter time.Time
	if err := db.Get(&updatedAfter, `SELECT updated_at FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if !updatedAfter.Equal(updatedBefore) {
		t.Fatalf("updated_at changed on reuse: %v -> %v", updatedBefore, updatedAfter)
	}

	code, err := totp.GenerateCode(first.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, code); err != nil {
		t.Fatalf("enabling with reused secret: %v", err)
	}
}

func TestTOTPSetupResetRotatesPendingSecret(t *testing.T) {
	manager, db := newTestManager(t)
	email := "totp-reset@example.com"
	agentID := createTOTPAgent(t, manager, email)

	first, err := manager.SetupTOTP(agentID, "LibreDesk", email, false)
	if err != nil {
		t.Fatal(err)
	}
	var storedFirst string
	if err := db.Get(&storedFirst, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}

	second, err := manager.SetupTOTP(agentID, "LibreDesk", email, true)
	if err != nil {
		t.Fatal(err)
	}
	if second.Secret == first.Secret {
		t.Fatal("reset=true returned the same secret")
	}
	var storedSecond string
	if err := db.Get(&storedSecond, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if storedSecond == storedFirst {
		t.Fatal("reset=true did not replace the stored secret")
	}
	if decrypted, err := crypto.Decrypt(storedSecond, testEncryptionKey); err != nil || decrypted != second.Secret {
		t.Fatalf("stored secret after reset = %q, err = %v, want %q", decrypted, err, second.Secret)
	}

	oldCode, err := totp.GenerateCode(first.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, oldCode); err != ErrInvalidTOTPCode {
		t.Fatalf("enable with old secret code = %v, want ErrInvalidTOTPCode", err)
	}
	newCode, err := totp.GenerateCode(second.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, newCode); err != nil {
		t.Fatalf("enable with new secret code: %v", err)
	}
}

func TestTOTPSetupReplacesUnusablePendingSecret(t *testing.T) {
	cases := []struct {
		name   string
		secret string
	}{
		{name: "corrupt ciphertext", secret: crypto.EncryptedPrefix + "not-ciphertext"},
		{name: "invalid base32", secret: "invalid base32 secret!"},
		{name: "empty secret", secret: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager, db := newTestManager(t)
			email := "totp-unusable@example.com"
			agentID := createTOTPAgent(t, manager, email)
			if _, err := db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, tc.secret, agentID); err != nil {
				t.Fatal(err)
			}

			setup, err := manager.SetupTOTP(agentID, "LibreDesk", email, false)
			if err != nil {
				t.Fatal(err)
			}
			if setup.Secret == "" || setup.Secret == tc.secret {
				t.Fatalf("setup secret = %q, want a fresh usable secret", setup.Secret)
			}
			var stored string
			if err := db.Get(&stored, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
				t.Fatal(err)
			}
			if !crypto.IsEncrypted(stored) {
				t.Fatalf("stored secret = %q, want encrypted value", stored)
			}
			if decrypted, err := crypto.Decrypt(stored, testEncryptionKey); err != nil || decrypted != setup.Secret {
				t.Fatalf("stored secret decrypts to %q, err = %v, want %q", decrypted, err, setup.Secret)
			}
			code, err := totp.GenerateCode(setup.Secret, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := manager.EnableTOTP(agentID, code); err != nil {
				t.Fatalf("enabling with replacement secret: %v", err)
			}
		})
	}
}

func TestTOTPSetupReusesLegacyPlaintextPendingSecret(t *testing.T) {
	manager, db := newTestManager(t)
	email := "totp-plaintext-pending@example.com"
	agentID := createTOTPAgent(t, manager, email)
	secret := "JBSWY3DPEHPK3PXP"
	if _, err := db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, secret, agentID); err != nil {
		t.Fatal(err)
	}

	setup, err := manager.SetupTOTP(agentID, "LibreDesk", email, false)
	if err != nil {
		t.Fatal(err)
	}
	if setup.Secret != secret {
		t.Fatalf("setup secret = %q, want legacy secret %q", setup.Secret, secret)
	}
	var stored string
	if err := db.Get(&stored, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if stored != secret {
		t.Fatalf("stored secret = %q, want legacy plaintext kept", stored)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnableTOTP(agentID, code); err != nil {
		t.Fatalf("enabling legacy plaintext secret: %v", err)
	}
}

func TestTOTPSetupRejectsEnabledUserOnReset(t *testing.T) {
	manager, db := newTestManager(t)
	email := "totp-enabled-reset@example.com"
	agentID := createTOTPAgent(t, manager, email)
	if _, err := db.Exec(`UPDATE users SET totp_secret = $1, totp_enabled = true WHERE id = $2`, "JBSWY3DPEHPK3PXP", agentID); err != nil {
		t.Fatal(err)
	}
	for _, reset := range []bool{false, true} {
		if _, err := manager.SetupTOTP(agentID, "LibreDesk", email, reset); err != ErrTOTPAlreadyEnabled {
			t.Fatalf("SetupTOTP(reset=%v) = %v, want ErrTOTPAlreadyEnabled", reset, err)
		}
	}
}

func TestSetTOTPSecretConditionalUpdate(t *testing.T) {
	manager, db := newTestManager(t)
	t.Run("does not overwrite enabled user", func(t *testing.T) {
		agentID := createTOTPAgent(t, manager, "totp-cas-enabled@example.com")
		if _, err := db.Exec(`UPDATE users SET totp_secret = $1, totp_enabled = true WHERE id = $2`, "JBSWY3DPEHPK3PXP", agentID); err != nil {
			t.Fatal(err)
		}
		res, err := manager.q.SetTOTPSecret.Exec(agentID, "enc:new", "JBSWY3DPEHPK3PXP", true)
		if err != nil {
			t.Fatal(err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		if affected != 0 {
			t.Fatalf("rows affected = %d, want 0", affected)
		}
		var stored string
		var enabled bool
		if err := db.Get(&stored, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
			t.Fatal(err)
		}
		if err := db.Get(&enabled, `SELECT totp_enabled FROM users WHERE id = $1`, agentID); err != nil {
			t.Fatal(err)
		}
		if stored != "JBSWY3DPEHPK3PXP" || !enabled {
			t.Fatalf("enabled user changed: secret=%q enabled=%v", stored, enabled)
		}
	})
	t.Run("requires matching pending secret", func(t *testing.T) {
		agentID := createTOTPAgent(t, manager, "totp-cas-mismatch@example.com")
		if _, err := db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, "old-secret", agentID); err != nil {
			t.Fatal(err)
		}
		res, err := manager.q.SetTOTPSecret.Exec(agentID, "new-secret", "other-secret", false)
		if err != nil {
			t.Fatal(err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			t.Fatal(err)
		}
		if affected != 0 {
			t.Fatalf("rows affected = %d, want 0", affected)
		}
		var stored string
		if err := db.Get(&stored, `SELECT totp_secret FROM users WHERE id = $1`, agentID); err != nil {
			t.Fatal(err)
		}
		if stored != "old-secret" {
			t.Fatalf("stored secret = %q, want old-secret", stored)
		}
	})
}

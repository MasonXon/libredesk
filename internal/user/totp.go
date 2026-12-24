package user

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"
)

// ErrInvalidTOTPCode is returned when a TOTP or recovery code does not match.
var ErrInvalidTOTPCode = errors.New("invalid two-factor code")

// ErrTOTPAlreadyEnabled is returned when setup is started while 2FA is on.
var ErrTOTPAlreadyEnabled = errors.New("two-factor authentication is already enabled")

var errEmptyTOTPSecret = errors.New("empty totp secret")

const (
	totpRecoveryCodeCount = 10
	totpRecoveryAlphabet  = "abcdefghjkmnpqrstuvwxyz23456789"
)

// TOTPSetup carries the values needed to enrol an authenticator app.
type TOTPSetup struct {
	Secret string
	URI    string
	QRCode string
}

// SetupTOTP starts enrolment by storing a pending secret that stays inactive until EnableTOTP confirms a code.
// It reuses a usable pending secret unless reset is set, so reloading the page does not invalidate the QR code.
func (u *Manager) SetupTOTP(id int, issuer, account string, reset bool) (TOTPSetup, error) {
	user, err := u.Get(id, "", nil)
	if err != nil {
		return TOTPSetup{}, err
	}
	if user.TOTPEnabled {
		return TOTPSetup{}, ErrTOTPAlreadyEnabled
	}

	if !reset {
		if secret, ok := u.pendingTOTPSecret(user); ok {
			key, err := totpKeyFromSecret(issuer, account, secret)
			if err == nil {
				return buildTOTPSetup(key)
			}
			u.lo.Error("error decoding pending totp secret", "user_id", id, "error", err)
		}
	}

	key, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: account})
	if err != nil {
		return TOTPSetup{}, fmt.Errorf("generating totp key: %w", err)
	}
	encryptedSecret, err := crypto.Encrypt(key.Secret(), u.encryptionKey)
	if err != nil {
		u.lo.Error("error encrypting totp secret", "user_id", id, "error", err)
		return TOTPSetup{}, fmt.Errorf("encrypting totp secret: %w", err)
	}
	res, err := u.q.SetTOTPSecret.Exec(id, encryptedSecret, user.TOTPSecret.String, reset)
	if err != nil {
		u.lo.Error("error storing totp secret", "user_id", id, "error", err)
		return TOTPSetup{}, fmt.Errorf("storing totp secret: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return TOTPSetup{}, fmt.Errorf("reading updated totp secret count: %w", err)
	}
	if affected == 0 {
		user, err = u.Get(id, "", nil)
		if err != nil {
			return TOTPSetup{}, err
		}
		if user.TOTPEnabled {
			return TOTPSetup{}, ErrTOTPAlreadyEnabled
		}
		if !reset {
			if secret, ok := u.pendingTOTPSecret(user); ok {
				key, err := totpKeyFromSecret(issuer, account, secret)
				if err == nil {
					return buildTOTPSetup(key)
				}
				u.lo.Error("error decoding pending totp secret", "user_id", id, "error", err)
			}
		}
		return TOTPSetup{}, envelope.NewError(envelope.GeneralError, u.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return buildTOTPSetup(key)
}

func (u *Manager) pendingTOTPSecret(user models.User) (string, bool) {
	if !user.TOTPSecret.Valid || user.TOTPSecret.String == "" {
		return "", false
	}
	secret, err := crypto.Decrypt(user.TOTPSecret.String, u.encryptionKey)
	if err != nil {
		u.lo.Error("error decrypting pending totp secret", "user_id", user.ID, "error", err)
		return "", false
	}
	if strings.TrimSpace(secret) == "" {
		u.lo.Error("pending totp secret is empty", "user_id", user.ID, "error", errEmptyTOTPSecret)
		return "", false
	}
	return secret, true
}

func totpKeyFromSecret(issuer, account, secret string) (*otp.Key, error) {
	normalized := strings.ToUpper(strings.TrimSpace(secret))
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(normalized)
	if err != nil {
		raw, err = base32.StdEncoding.DecodeString(normalized)
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errEmptyTOTPSecret
	}
	return totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: account, Secret: raw})
}

func buildTOTPSetup(key *otp.Key) (TOTPSetup, error) {
	uri := key.URL()
	png, err := qrcode.Encode(uri, qrcode.Medium, 512)
	if err != nil {
		return TOTPSetup{}, fmt.Errorf("encoding totp qr code: %w", err)
	}
	return TOTPSetup{
		Secret: key.Secret(),
		URI:    uri,
		QRCode: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	}, nil
}

// EnableTOTP confirms the pending secret and returns fresh one-time recovery codes.
func (u *Manager) EnableTOTP(id int, code string) ([]string, error) {
	user, err := u.Get(id, "", nil)
	if err != nil {
		return nil, err
	}
	if !user.TOTPSecret.Valid || user.TOTPSecret.String == "" {
		return nil, ErrInvalidTOTPCode
	}
	secret, err := crypto.Decrypt(user.TOTPSecret.String, u.encryptionKey)
	if err != nil {
		u.lo.Error("error decrypting totp secret", "user_id", id, "error", err)
		return nil, ErrInvalidTOTPCode
	}
	if !totp.Validate(strings.TrimSpace(code), secret) {
		return nil, ErrInvalidTOTPCode
	}

	codes := make([]string, 0, totpRecoveryCodeCount)
	hashes := make([]string, 0, totpRecoveryCodeCount)
	for range totpRecoveryCodeCount {
		code, err := newRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
		hashes = append(hashes, hashRecoveryCode(code))
	}
	raw, err := json.Marshal(hashes)
	if err != nil {
		return nil, fmt.Errorf("encoding recovery codes: %w", err)
	}
	if _, err := u.q.EnableTOTP.Exec(id, raw); err != nil {
		u.lo.Error("error enabling totp", "user_id", id, "error", err)
		return nil, fmt.Errorf("enabling totp: %w", err)
	}
	return codes, nil
}

// DisableTOTP turns 2FA off after verifying a current TOTP or recovery code.
func (u *Manager) DisableTOTP(id int, code string) error {
	user, err := u.Get(id, "", nil)
	if err != nil {
		return err
	}
	if !user.TOTPEnabled {
		return nil
	}
	if err := u.VerifyTOTP(user, code); err != nil {
		return err
	}
	if _, err := u.q.DisableTOTP.Exec(id); err != nil {
		u.lo.Error("error disabling totp", "user_id", id, "error", err)
		return fmt.Errorf("disabling totp: %w", err)
	}
	return nil
}

// VerifyTOTP checks a dynamic or recovery code for a user that has 2FA enabled.
// Recovery codes are consumed on success.
func (u *Manager) VerifyTOTP(user models.User, code string) error {
	if !user.TOTPEnabled {
		return nil
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return ErrInvalidTOTPCode
	}
	if user.TOTPSecret.Valid {
		secret, err := crypto.Decrypt(user.TOTPSecret.String, u.encryptionKey)
		if err != nil {
			u.lo.Error("error decrypting totp secret", "user_id", user.ID, "error", err)
			return ErrInvalidTOTPCode
		}
		if totp.Validate(code, secret) {
			return nil
		}
	}
	return u.consumeRecoveryCode(user, code)
}

func (u *Manager) consumeRecoveryCode(user models.User, code string) error {
	res, err := u.q.ConsumeTOTPRecoveryCode.Exec(user.ID, hashRecoveryCode(code))
	if err != nil {
		u.lo.Error("error consuming totp recovery code", "user_id", user.ID, "error", err)
		return fmt.Errorf("consuming recovery code: %w", err)
	}
	// The UPDATE only matches while the hash is still stored, so a used code cannot be replayed.
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("reading consumed recovery code count: %w", err)
	}
	if affected == 0 {
		return ErrInvalidTOTPCode
	}
	return nil
}

func newRecoveryCode() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating recovery code: %w", err)
	}
	out := make([]byte, 0, len(buf)+1)
	for i, b := range buf {
		if i == 5 {
			out = append(out, '-')
		}
		out = append(out, totpRecoveryAlphabet[int(b)%len(totpRecoveryAlphabet)])
	}
	return string(out), nil
}

func hashRecoveryCode(code string) string {
	normalized := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code)))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

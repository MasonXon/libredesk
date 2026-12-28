package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/knadh/koanf/v2"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
	"golang.org/x/crypto/bcrypt"
)

func TestLoginLockoutEmailNormalization(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{" Jane@Example.COM ", "jane@example.com"},
		{"jane@example.com", "jane@example.com"},
		{"\tJANE@Example.com\n", "jane@example.com"},
		{"", ""},
	} {
		if got := normalizeLoginEmail(tc.in); got != tc.want {
			t.Fatalf("normalizeLoginEmail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if loginFailureKey("A@B.com") != loginFailureKey(" a@b.com ") {
		t.Fatal("failure keys differ for the same normalized email")
	}
	if loginLockKey("A@B.com") != loginLockKey("a@b.com") {
		t.Fatal("lock keys differ for the same normalized email")
	}
}

func TestLoginLockoutConfigDefaults(t *testing.T) {
	original := ko
	t.Cleanup(func() { ko = original })

	t.Run("unset uses defaults", func(t *testing.T) {
		ko = koanf.New(".")
		cfg := loadLoginLockoutConfig()
		if !cfg.enabled {
			t.Fatal("lockout should default to enabled")
		}
		if cfg.max != loginLockoutDefaultMaxFailures || cfg.window != loginLockoutDefaultWindow || cfg.duration != loginLockoutDefaultDuration {
			t.Fatalf("config = %+v, want defaults", cfg)
		}
	})

	t.Run("non-positive values fall back", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutMaxFailuresKey, 0)
		setKoanf(t, loginLockoutWindowKey, "0s")
		setKoanf(t, loginLockoutDurationKey, "-1m")
		cfg := loadLoginLockoutConfig()
		if cfg.max != loginLockoutDefaultMaxFailures || cfg.window != loginLockoutDefaultWindow || cfg.duration != loginLockoutDefaultDuration {
			t.Fatalf("config = %+v, want defaults", cfg)
		}
	})

	t.Run("sub-millisecond durations fall back", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutWindowKey, 500*time.Microsecond)
		setKoanf(t, loginLockoutDurationKey, 500*time.Microsecond)
		cfg := loadLoginLockoutConfig()
		if cfg.window != loginLockoutDefaultWindow || cfg.duration != loginLockoutDefaultDuration {
			t.Fatalf("config = %+v, want defaults", cfg)
		}
	})

	t.Run("configured values win", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutMaxFailuresKey, 2)
		setKoanf(t, loginLockoutWindowKey, "5m")
		setKoanf(t, loginLockoutDurationKey, "30m")
		cfg := loadLoginLockoutConfig()
		if cfg.max != 2 || cfg.window != 5*time.Minute || cfg.duration != 30*time.Minute {
			t.Fatalf("config = %+v, want configured values", cfg)
		}
	})

	t.Run("explicitly disabled", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutEnabledKey, false)
		if loadLoginLockoutConfig().enabled {
			t.Fatal("lockout should report disabled")
		}
	})
}

func TestLoginLockoutCounters(t *testing.T) {
	original := ko
	t.Cleanup(func() { ko = original })

	t.Run("threshold locks and the lock expires", func(t *testing.T) {
		ko = koanf.New(".")
		app, mr, rd := newLoginLockoutApp(t)
		const email = "A@B.com"

		for i := 1; i <= 4; i++ {
			if locked, retry := recordLoginFailure(app, email); locked || retry != 0 {
				t.Fatalf("attempt %d locked (%v, %v), want allowed", i, locked, retry)
			}
		}
		if n, err := rd.Get(t.Context(), loginFailureKey(email)).Int(); err != nil || n != 4 {
			t.Fatalf("failure count = %d, err = %v, want 4", n, err)
		}
		if locked, _ := checkLoginLocked(app, email); locked {
			t.Fatal("account locked below the threshold")
		}

		locked, retry := recordLoginFailure(app, email)
		if !locked || retry != loginLockoutDefaultDuration {
			t.Fatalf("fifth attempt = (%v, %v), want locked for the full duration", locked, retry)
		}
		if mr.Exists(loginFailureKey(email)) {
			t.Fatal("failure counter survived the lock")
		}
		if locked, retry := checkLoginLocked(app, email); !locked || retry <= 0 {
			t.Fatalf("lock check = (%v, %v), want locked", locked, retry)
		}

		mr.FastForward(loginLockoutDefaultDuration)
		if locked, retry := checkLoginLocked(app, email); locked || retry != 0 {
			t.Fatalf("lock survived its duration: (%v, %v)", locked, retry)
		}
		// The counter restarts from zero, so one failure must not re-lock.
		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("first failure after unlock re-locked the account")
		}
	})

	t.Run("failures after the lock are ignored", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutMaxFailuresKey, 2)
		setKoanf(t, loginLockoutWindowKey, "15m")
		setKoanf(t, loginLockoutDurationKey, "5m")
		app, mr, rd := newLoginLockoutApp(t)
		const email = "A@B.com"

		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("first failure locked below the threshold")
		}
		if locked, retry := recordLoginFailure(app, email); !locked || retry != 5*time.Minute {
			t.Fatalf("threshold attempt = (%v, %v), want locked for 5m", locked, retry)
		}
		lockTTL, err := rd.PTTL(t.Context(), loginLockKey(email)).Result()
		if err != nil {
			t.Fatal(err)
		}

		// In-flight requests report their failure after the lock already exists. They must not
		// recreate the counter or push the lock out.
		for i := 0; i < 4; i++ {
			if locked, retry := recordLoginFailure(app, email); locked || retry != 0 {
				t.Fatalf("straggler %d = (%v, %v), want allowed and untouched", i+1, locked, retry)
			}
		}
		if mr.Exists(loginFailureKey(email)) {
			t.Fatalf("straggler recreated the failure counter: %v", mr.Keys())
		}
		afterTTL, err := rd.PTTL(t.Context(), loginLockKey(email)).Result()
		if err != nil {
			t.Fatal(err)
		}
		if afterTTL != lockTTL {
			t.Fatalf("lock ttl changed from %v to %v", lockTTL, afterTTL)
		}
	})

	t.Run("failure window resets the counter", func(t *testing.T) {
		ko = koanf.New(".")
		app, mr, _ := newLoginLockoutApp(t)
		const email = "A@B.com"

		for i := 0; i < 4; i++ {
			if locked, _ := recordLoginFailure(app, email); locked {
				t.Fatalf("attempt %d locked below the threshold", i+1)
			}
		}
		mr.FastForward(loginLockoutDefaultWindow)
		if mr.Exists(loginFailureKey(email)) {
			t.Fatal("counter survived the failure window")
		}
		for i := 1; i <= 4; i++ {
			if locked, _ := recordLoginFailure(app, email); locked {
				t.Fatalf("attempt %d after the window locked the account", i)
			}
		}
		if locked, _ := recordLoginFailure(app, email); !locked {
			t.Fatal("the full threshold after the window did not lock")
		}
	})

	t.Run("success clears the counter", func(t *testing.T) {
		ko = koanf.New(".")
		app, mr, rd := newLoginLockoutApp(t)
		const email = "A@B.com"

		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("first failure locked the account")
		}
		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("second failure locked the account")
		}
		clearLoginFailures(app, email)
		if mr.Exists(loginFailureKey(email)) {
			t.Fatal("counter survived a successful login")
		}
		clearLoginFailures(app, email)
		for i := 1; i <= 4; i++ {
			if locked, _ := recordLoginFailure(app, email); locked {
				t.Fatalf("recount attempt %d locked the account", i)
			}
		}
		if n, err := rd.Get(t.Context(), loginFailureKey(email)).Int(); err != nil || n != 4 {
			t.Fatalf("failure count = %d, err = %v, want 4", n, err)
		}
	})

	t.Run("configured thresholds and ttl", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutMaxFailuresKey, 2)
		setKoanf(t, loginLockoutWindowKey, "3m")
		setKoanf(t, loginLockoutDurationKey, "7m")
		app, mr, rd := newLoginLockoutApp(t)
		const email = "A@B.com"

		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("first failure locked at a threshold of two")
		}
		if ttl := mr.TTL(loginFailureKey(email)); ttl != 3*time.Minute {
			t.Fatalf("counter ttl = %v, want 3m", ttl)
		}
		if locked, retry := recordLoginFailure(app, email); !locked || retry != 7*time.Minute {
			t.Fatalf("second failure = (%v, %v), want locked for 7m", locked, retry)
		}
		if ttl := mr.TTL(loginLockKey(email)); ttl != 7*time.Minute {
			t.Fatalf("lock ttl = %v, want 7m", ttl)
		}
		if _, err := rd.Get(t.Context(), loginFailureKey(email)).Result(); !errors.Is(err, redis.Nil) {
			t.Fatalf("failure counter survived the lock: err = %v", err)
		}
	})

	t.Run("disabled skips redis", func(t *testing.T) {
		ko = koanf.New(".")
		setKoanf(t, loginLockoutEnabledKey, false)
		app, mr, rd := newLoginLockoutApp(t)
		const email = "A@B.com"

		if err := rd.Set(t.Context(), loginLockKey(email), "1", time.Minute).Err(); err != nil {
			t.Fatal(err)
		}
		if locked, retry := checkLoginLocked(app, email); locked || retry != 0 {
			t.Fatalf("disabled lockout still locked: (%v, %v)", locked, retry)
		}
		for i := 0; i < 10; i++ {
			if locked, _ := recordLoginFailure(app, email); locked {
				t.Fatal("disabled lockout locked an account")
			}
		}
		clearLoginFailures(app, email)
		if !mr.Exists(loginLockKey(email)) || mr.Exists(loginFailureKey(email)) {
			t.Fatalf("disabled lockout changed redis keys: %v", mr.Keys())
		}
	})

	t.Run("missing redis fails open", func(t *testing.T) {
		ko = koanf.New(".")
		lo := logf.New(logf.Opts{Writer: io.Discard})
		app := &App{lo: &lo}
		if locked, retry := checkLoginLocked(app, "A@B.com"); locked || retry != 0 {
			t.Fatalf("nil redis locked the request: (%v, %v)", locked, retry)
		}
		if locked, _ := recordLoginFailure(app, "A@B.com"); locked {
			t.Fatal("nil redis locked the account")
		}
		clearLoginFailures(app, "A@B.com")
	})

	t.Run("redis errors fail open", func(t *testing.T) {
		ko = koanf.New(".")
		app, mr, _ := newLoginLockoutApp(t)
		const email = "A@B.com"

		mr.SetError("storage unavailable")
		if locked, retry := checkLoginLocked(app, email); locked || retry != 0 {
			t.Fatalf("redis outage locked the request: (%v, %v)", locked, retry)
		}
		if locked, _ := recordLoginFailure(app, email); locked {
			t.Fatal("redis outage locked the account")
		}
		clearLoginFailures(app, email)
	})
}

func TestLoginLockoutBlocksRepeatedFailures(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_sequence")
	hash := loginLockoutHash(t)
	f.newUser(t, "agent", "locked-agent@example.com", true, hash)
	const body = `{"email":"locked-agent@example.com","password":"nope"}`

	for i := 1; i < loginLockoutDefaultMaxFailures; i++ {
		r := loginLockoutRequest(t, f, body)
		requireStatus(t, r, fasthttp.StatusBadRequest)
		requireLoginLockoutError(t, f.app, r, "InputException", "user.invalidEmailPassword")
		if r.RequestCtx.Response.Header.Peek("Retry-After") != nil {
			t.Fatalf("attempt %d set Retry-After", i)
		}
	}

	locked := loginLockoutRequest(t, f, body)
	requireStatus(t, locked, fasthttp.StatusTooManyRequests)
	requireLoginLockoutError(t, f.app, locked, "RateLimitException", "auth.tooManyLoginAttempts")
	retryAfter := string(locked.RequestCtx.Response.Header.Peek("Retry-After"))
	if retryAfter == "" || retryAfter == "0" {
		t.Fatalf("Retry-After = %q, want a positive number of seconds", retryAfter)
	}

	// The lock is checked before bcrypt, so the right password stays rejected.
	correct := loginLockoutRequest(t, f, `{"email":"locked-agent@example.com","password":"secret"}`)
	requireStatus(t, correct, fasthttp.StatusTooManyRequests)
	requireLoginLockoutError(t, f.app, correct, "RateLimitException", "auth.tooManyLoginAttempts")
	if len(correct.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("locked login issued a session cookie")
	}

	// Retry-After tracks the remaining lock rather than the configured duration.
	f.mr.FastForward(loginLockoutDefaultDuration - 5*time.Minute)
	partial := loginLockoutRequest(t, f, body)
	requireStatus(t, partial, fasthttp.StatusTooManyRequests)
	if got := string(partial.RequestCtx.Response.Header.Peek("Retry-After")); got != "300" {
		t.Fatalf("Retry-After = %q, want 300 seconds", got)
	}

	f.mr.FastForward(5 * time.Minute)
	after := loginLockoutRequest(t, f, `{"email":"locked-agent@example.com","password":"secret"}`)
	requireStatus(t, after, fasthttp.StatusOK)
	if len(after.RequestCtx.Response.Header.PeekCookie("libredesk_session")) == 0 {
		t.Fatal("login after unlock issued no session cookie")
	}
}

func TestLoginLockoutSharesCounterPerAccount(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_identity")
	hash := loginLockoutHash(t)
	f.newUser(t, "agent", "shared@example.com", true, hash)
	f.newUser(t, "contact", "shared-portal@example.com", true, hash)

	attempts := []string{
		`{"email":"Shared@Example.com","password":"nope","audience":"agent"}`,
		`{"email":" shared@example.com ","password":"nope","audience":"portal"}`,
		`{"email":"SHARED@EXAMPLE.COM","password":"nope"}`,
		`{"email":"shared@example.com","password":"nope","audience":"agent"}`,
	}
	for _, body := range attempts {
		requireStatus(t, loginLockoutRequest(t, f, body), fasthttp.StatusBadRequest)
	}

	// Casing, padding, and the login tab all land on the same key, so the next failure locks.
	final := loginLockoutRequest(t, f, `{"email":"shared@example.com","password":"nope","audience":"portal"}`)
	requireStatus(t, final, fasthttp.StatusTooManyRequests)
	otherTab := loginLockoutRequest(t, f, `{"email":"SHARED@example.com","password":"secret","audience":"agent"}`)
	requireStatus(t, otherTab, fasthttp.StatusTooManyRequests)

	// A separate address keeps its own full budget.
	for i := 1; i < loginLockoutDefaultMaxFailures; i++ {
		requireStatus(t, loginLockoutRequest(t, f, `{"email":"shared-portal@example.com","password":"nope","audience":"portal"}`), fasthttp.StatusBadRequest)
	}
	requireStatus(t, loginLockoutRequest(t, f, `{"email":"shared-portal@example.com","password":"nope","audience":"portal"}`), fasthttp.StatusTooManyRequests)
}

func TestLoginLockoutResponsesDoNotRevealAccounts(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_enumeration")
	hash := loginLockoutHash(t)
	f.newUser(t, "agent", "known@example.com", true, hash)
	known := `{"email":"known@example.com","password":"nope"}`
	unknown := `{"email":"nobody@example.com","password":"nope"}`

	for i := 1; i <= loginLockoutDefaultMaxFailures; i++ {
		knownResp := loginLockoutRequest(t, f, known)
		unknownResp := loginLockoutRequest(t, f, unknown)
		if knownResp.RequestCtx.Response.StatusCode() != unknownResp.RequestCtx.Response.StatusCode() {
			t.Fatalf("attempt %d status differs: %d vs %d", i, knownResp.RequestCtx.Response.StatusCode(), unknownResp.RequestCtx.Response.StatusCode())
		}
		if !bytes.Equal(knownResp.RequestCtx.Response.Body(), unknownResp.RequestCtx.Response.Body()) {
			t.Fatalf("attempt %d body differs: %s vs %s", i, knownResp.RequestCtx.Response.Body(), unknownResp.RequestCtx.Response.Body())
		}
		knownRetry := string(knownResp.RequestCtx.Response.Header.Peek("Retry-After"))
		unknownRetry := string(unknownResp.RequestCtx.Response.Header.Peek("Retry-After"))
		if knownRetry != unknownRetry {
			t.Fatalf("attempt %d Retry-After differs: %q vs %q", i, knownRetry, unknownRetry)
		}
		if strings.Contains(string(knownResp.RequestCtx.Response.Body()), "@example.com") {
			t.Fatalf("attempt %d echoed the email address", i)
		}
	}

	// Locked responses stay identical too, including the remaining lock time.
	lockedKnown := loginLockoutRequest(t, f, known)
	lockedUnknown := loginLockoutRequest(t, f, unknown)
	requireStatus(t, lockedKnown, fasthttp.StatusTooManyRequests)
	requireStatus(t, lockedUnknown, fasthttp.StatusTooManyRequests)
	requireLoginLockoutError(t, f.app, lockedKnown, "RateLimitException", "auth.tooManyLoginAttempts")
	requireLoginLockoutError(t, f.app, lockedUnknown, "RateLimitException", "auth.tooManyLoginAttempts")
	if got := string(lockedKnown.RequestCtx.Response.Header.Peek("Retry-After")); got != string(lockedUnknown.RequestCtx.Response.Header.Peek("Retry-After")) {
		t.Fatalf("locked Retry-After differs: %q vs %q", got, string(lockedUnknown.RequestCtx.Response.Header.Peek("Retry-After")))
	}
}

func TestLoginLockoutClearsOnSuccessfulLogin(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_success")
	hash := loginLockoutHash(t)
	f.newUser(t, "agent", "reset@example.com", true, hash)
	wrong := `{"email":"reset@example.com","password":"nope"}`
	right := `{"email":"reset@example.com","password":"secret"}`

	for i := 0; i < loginLockoutDefaultMaxFailures-1; i++ {
		requireStatus(t, loginLockoutRequest(t, f, wrong), fasthttp.StatusBadRequest)
	}
	if f.mr.TTL(loginFailureKey("reset@example.com")) <= 0 {
		t.Fatal("failures were not counted")
	}
	requireStatus(t, loginLockoutRequest(t, f, right), fasthttp.StatusOK)
	if f.mr.Exists(loginFailureKey("reset@example.com")) {
		t.Fatal("successful login left the failure counter behind")
	}

	for i := 1; i < loginLockoutDefaultMaxFailures; i++ {
		requireStatus(t, loginLockoutRequest(t, f, wrong), fasthttp.StatusBadRequest)
	}
	requireStatus(t, loginLockoutRequest(t, f, wrong), fasthttp.StatusTooManyRequests)
}

func TestLoginLockoutTwoFactorFailuresAreSeparate(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_totp")
	hash := loginLockoutHash(t)
	agentID := f.newUser(t, "agent", "totp-lockout@example.com", true, hash)
	f.enableTOTP(t, agentID)
	wrong := `{"email":"totp-lockout@example.com","password":"nope"}`

	for i := 0; i < loginLockoutDefaultMaxFailures-1; i++ {
		requireStatus(t, loginLockoutRequest(t, f, wrong), fasthttp.StatusBadRequest)
	}
	if f.mr.TTL(loginFailureKey("totp-lockout@example.com")) <= 0 {
		t.Fatal("password failures were not counted")
	}

	// A correct password clears the counter before the challenge is handed out, so a
	// mistyped second factor cannot trip the account lockout.
	r := loginLockoutRequest(t, f, `{"email":"totp-lockout@example.com","password":"secret"}`)
	requireStatus(t, r, fasthttp.StatusOK)
	var challengeBody struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &challengeBody); err != nil {
		t.Fatal(err)
	}
	if !challengeBody.Data.TwoFactorRequired || challengeBody.Data.Challenge == "" {
		t.Fatalf("login did not start a challenge: %s", r.RequestCtx.Response.Body())
	}
	if f.mr.Exists(loginFailureKey("totp-lockout@example.com")) {
		t.Fatal("challenge issue left the failure counter behind")
	}

	for i := 0; i < loginLockoutDefaultMaxFailures+2; i++ {
		verify := f.request("POST", testAppBaseURL+"/api/v1/auth/login/2fa",
			`{"challenge":"`+challengeBody.Data.Challenge+`","code":"000000"}`, nil, "")
		if err := handleLogin2FA(verify); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, verify, fasthttp.StatusBadRequest)
	}
	for _, key := range f.mr.Keys() {
		if strings.HasPrefix(key, loginFailPrefix) || strings.HasPrefix(key, loginLockPrefix) {
			t.Fatalf("two-factor failures wrote an account lockout key: %s", key)
		}
	}
	requireStatus(t, loginLockoutRequest(t, f, wrong), fasthttp.StatusBadRequest)
}

func TestLoginLockoutIgnoresServerErrors(t *testing.T) {
	f := newPortalAPIFixture(t, "login_lockout_db_error")
	hash := loginLockoutHash(t)
	f.newUser(t, "agent", "dberror@example.com", true, hash)
	body := `{"email":"dberror@example.com","password":"nope"}`

	// Closing the pool turns VerifyPassword into a GeneralException, which is the operator's
	// problem and must not spend the account's attempt budget.
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2*loginLockoutDefaultMaxFailures; i++ {
		r := loginLockoutRequest(t, f, body)
		requireStatus(t, r, fasthttp.StatusInternalServerError)
		requireLoginLockoutError(t, f.app, r, "GeneralException", "globals.messages.somethingWentWrong")
		if len(r.RequestCtx.Response.Header.Peek("Retry-After")) > 0 {
			t.Fatalf("attempt %d set Retry-After on a server error", i+1)
		}
	}
	for _, key := range f.mr.Keys() {
		if strings.HasPrefix(key, loginFailPrefix) || strings.HasPrefix(key, loginLockPrefix) {
			t.Fatalf("server error wrote an account lockout key: %s", key)
		}
	}
}

func newLoginLockoutApp(t *testing.T) (*App, *miniredis.Miniredis, *redis.Client) {
	t.Helper()
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	return &App{redis: rd, lo: &lo}, mr, rd
}

func setKoanf(t *testing.T, key string, value any) {
	t.Helper()
	if err := ko.Set(key, value); err != nil {
		t.Fatalf("set config %s: %v", key, err)
	}
}

func loginLockoutHash(t *testing.T) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

func loginLockoutRequest(t *testing.T, f portalAPIFixture, body string) *fastglue.Request {
	t.Helper()
	r := f.request("POST", testAppBaseURL+"/api/v1/auth/login", body, nil, "")
	if err := handleLogin(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func requireLoginLockoutError(t *testing.T, app *App, r *fastglue.Request, wantType, wantMessageKey string) {
	t.Helper()
	var body struct {
		Message   string `json:"message"`
		ErrorType string `json:"error_type"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ErrorType != wantType {
		t.Fatalf("error type = %q, want %q; body=%s", body.ErrorType, wantType, r.RequestCtx.Response.Body())
	}
	if want := app.i18n.T(wantMessageKey); body.Message != want {
		t.Fatalf("error message = %q, want %q", body.Message, want)
	}
}

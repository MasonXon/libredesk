package main

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// The knobs are read per request off the global koanf instance, like auth.local_login_enabled,
// so a running process picks up values merged into ko without restarting the app.
const (
	loginLockoutEnabledKey     = "auth.login_lockout.enabled"
	loginLockoutMaxFailuresKey = "auth.login_lockout.max_failures"
	loginLockoutWindowKey      = "auth.login_lockout.failure_window"
	loginLockoutDurationKey    = "auth.login_lockout.lockout_duration"

	loginFailPrefix = "login:fail:"
	loginLockPrefix = "login:lock:"

	loginLockoutDefaultMaxFailures = 5
	loginLockoutDefaultWindow      = 15 * time.Minute
	loginLockoutDefaultDuration    = 15 * time.Minute
)

type loginLockoutConfig struct {
	enabled  bool
	max      int
	window   time.Duration
	duration time.Duration
}

// loadLoginLockoutConfig falls back to defaults on unset or invalid values. Durations shorter
// than one millisecond are invalid because the Redis TTLs are millisecond resolution: a
// sub-millisecond window would expire the counter instantly and silently disable the lockout.
func loadLoginLockoutConfig() loginLockoutConfig {
	cfg := loginLockoutConfig{
		enabled:  !ko.Exists(loginLockoutEnabledKey) || ko.Bool(loginLockoutEnabledKey),
		max:      ko.Int(loginLockoutMaxFailuresKey),
		window:   ko.Duration(loginLockoutWindowKey),
		duration: ko.Duration(loginLockoutDurationKey),
	}
	if cfg.max <= 0 {
		cfg.max = loginLockoutDefaultMaxFailures
	}
	if cfg.window < time.Millisecond {
		cfg.window = loginLockoutDefaultWindow
	}
	if cfg.duration < time.Millisecond {
		cfg.duration = loginLockoutDefaultDuration
	}
	return cfg
}

// normalizeLoginEmail is the lockout identity: the same account typed with different casing
// or stray padding must not hand an attacker extra attempts.
func normalizeLoginEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func loginFailureKey(email string) string {
	return loginFailPrefix + normalizeLoginEmail(email)
}

func loginLockKey(email string) string {
	return loginLockPrefix + normalizeLoginEmail(email)
}

// recordLoginFailureScript counts one failed attempt, setting the window TTL only on the first
// increment so the window does not slide, and locks the account on the attempt that reaches the
// threshold. The counter is dropped once locked so the next window starts from zero. Bounded
// concurrency means in-flight requests can still report a failure after the lock exists, so the
// guard keeps a locked account's counter empty and its lock TTL from being extended.
var recordLoginFailureScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then
	return 0
end
local n = redis.call('INCR', KEYS[1])
if n == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
if n >= tonumber(ARGV[3]) then
	redis.call('SET', KEYS[2], '1', 'PX', ARGV[2])
	redis.call('DEL', KEYS[1])
end
return n
`)

// checkLoginLocked reports whether the account is locked out and how much of the lock is left.
func checkLoginLocked(app *App, email string) (bool, time.Duration) {
	if !loadLoginLockoutConfig().enabled || app.redis == nil {
		return false, 0
	}
	ttl, err := app.redis.PTTL(context.Background(), loginLockKey(email)).Result()
	if err != nil {
		app.lo.Warn("login lockout unavailable, allowing login", "error", err)
		return false, 0
	}
	if ttl <= 0 {
		return false, 0
	}
	return true, ttl
}

// recordLoginFailure counts one failed password login and locks the account at the threshold.
func recordLoginFailure(app *App, email string) (bool, time.Duration) {
	cfg := loadLoginLockoutConfig()
	if !cfg.enabled || app.redis == nil {
		return false, 0
	}
	n, err := recordLoginFailureScript.Run(context.Background(), app.redis,
		[]string{loginFailureKey(email), loginLockKey(email)},
		cfg.window.Milliseconds(), cfg.duration.Milliseconds(), cfg.max).Int()
	if err != nil {
		app.lo.Warn("login failure counting unavailable, allowing login", "error", err)
		return false, 0
	}
	if n < cfg.max {
		return false, 0
	}
	return true, cfg.duration
}

func clearLoginFailures(app *App, email string) {
	if !loadLoginLockoutConfig().enabled || app.redis == nil {
		return
	}
	if err := app.redis.Del(context.Background(), loginFailureKey(email)).Err(); err != nil {
		app.lo.Warn("error clearing login failures", "error", err)
	}
}

// sendLoginLocked answers with the shared rate-limit envelope plus the remaining lock time,
// without revealing whether the account exists or which login tab it belongs to.
func sendLoginLocked(app *App, r *fastglue.Request, retryAfter time.Duration) error {
	seconds := int64(math.Ceil(retryAfter.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	r.RequestCtx.Response.Header.Set("Retry-After", strconv.FormatInt(seconds, 10))
	return r.SendErrorEnvelope(fasthttp.StatusTooManyRequests, app.i18n.T("auth.tooManyLoginAttempts"), nil, envelope.RateLimitError)
}

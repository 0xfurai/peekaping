package bruteforce

import (
	"context"
	"net/http"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/httpx"
	"peekaping/internal/utils"

	"go.uber.org/dig"
	"go.uber.org/zap"
)

func RegisterDependencies(container *dig.Container) error {
	return utils.Provide(container, NewSQLRepository, NewService, NewGuard, NewAccountGuard, NewStatusPageGuard, NewStateCleaner)
}

// NewGuard creates a new bruteforce Guard with sensible defaults for login protection
func NewGuard(
	Service Service,
	Logger *zap.SugaredLogger,
	config *config.Config,
	trustedProxies *httpx.TrustedProxies,
) *Guard {
	cfg := addressGuardConfig(config, trustedProxies)

	// Use IP + email for key extraction to track per user per IP
	keyExtractor := KeyByIPAndBodyField("email", trustedProxies)

	guard := New(cfg, Service, keyExtractor, Logger)

	return guard
}

// AccountGuard is the second guard on the login: it counts an account's failed logins whatever
// address they come from. It is its own type so that the container can provide it beside the
// Guard that counts per address.
type AccountGuard struct{ *Guard }

// NewAccountGuard creates the per-account guard for the login. It stops guessing spread over many
// addresses: a lock lasts the lockout, but the failure count is kept until the window has passed,
// so each further failure after a lock ends locks the account again. After an attack stops, the
// owner is back in within the window at most; one that keeps going can keep the account locked.
func NewAccountGuard(
	Service Service,
	Logger *zap.SugaredLogger,
	config *config.Config,
) *AccountGuard {
	return &AccountGuard{New(accountGuardConfig(config), Service, KeyByAccountEmail(), Logger)}
}

// StatusPageGuard is the guard on unlocking a status page with its password. It is its own type for
// the same reason as AccountGuard.
type StatusPageGuard struct{ *Guard }

// NewStatusPageGuard creates the guard that counts the wrong passwords an address gives for one
// status page, on the limits of the login's per-address guard. Pages are counted apart, and other
// visitors are never locked out by one who guesses.
func NewStatusPageGuard(
	Service Service,
	Logger *zap.SugaredLogger,
	config *config.Config,
	trustedProxies *httpx.TrustedProxies,
) *StatusPageGuard {
	key := func(r *http.Request) (string, error) {
		return "status-page:" + trustedProxies.ClientIP(r) + ":" + r.PathValue("slug"), nil
	}
	return &StatusPageGuard{New(addressGuardConfig(config, trustedProxies), Service, key, Logger)}
}

// addressGuardConfig is what the guards that count per address run on. The cleanup of
// login state reads its window from here too, so the two can't disagree on when one is over.
func addressGuardConfig(config *config.Config, trustedProxies *httpx.TrustedProxies) Config {
	return Config{
		MaxAttempts:     config.BruteforceMaxAttempts,
		Window:          config.BruteforceWindow,
		Lockout:         config.BruteforceLockout,
		FailureStatuses: []int{401, 403},
		TrustedProxies:  trustedProxies,
	}
}

// accountGuardConfig is what the per-account guard runs on, shared with the cleanup the same way.
func accountGuardConfig(config *config.Config) Config {
	return Config{
		MaxAttempts:     config.BruteforceAccountMaxAttempts,
		Window:          config.BruteforceAccountWindow,
		Lockout:         config.BruteforceAccountLockout,
		FailureStatuses: []int{401, 403},
	}
}

// StateCleaner deletes the login state the guards no longer need: the rows whose failure window
// is over and whose lock has ended, which each guard would treat as a fresh key anyway. Without
// it, failed logins under new emails or from new addresses grow the table without bound.
type StateCleaner struct {
	repo                         Repository
	addressWindow, accountWindow time.Duration
}

// NewStateCleaner takes the windows from the same configuration, and the same defaults, as the
// guards, so that a row goes only when its guard would start over on it.
func NewStateCleaner(repo Repository, config *config.Config) *StateCleaner {
	return &StateCleaner{
		repo:          repo,
		addressWindow: addressGuardConfig(config, nil).withDefaults().Window,
		accountWindow: accountGuardConfig(config).withDefaults().Window,
	}
}

// DeleteExpired deletes the rows that have expired at now, and returns how many it deleted. A nil
// cleaner deletes nothing: an interface that holds one is not nil.
func (c *StateCleaner) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	if c == nil {
		return 0, nil
	}
	return c.repo.DeleteExpired(ctx, now, c.addressWindow, c.accountWindow)
}

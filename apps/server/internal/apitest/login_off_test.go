package apitest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"peekaping/internal/config"
	"peekaping/internal/dbtx"
	"peekaping/internal/modules/auth"
	"peekaping/internal/modules/workspace"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

// PP-412: an install with login off (DISABLE_AUTH), for one person at home.

const openSessionPath = "/api/v1/auth/open-session"

func withLoginOff(cfg *config.Config) { cfg.DisableAuth = true }

// onDatabaseOf opens the database of first again, as a restart with other settings does
func onDatabaseOf(first *app) func(*config.Config) {
	return func(cfg *config.Config) { cfg.DBName, cfg.DBType = first.cfg.DBName, first.cfg.DBType }
}

func (a *app) openSession(t *testing.T, creds ...credentials) *httptest.ResponseRecorder {
	t.Helper()
	return a.request(t, http.MethodPost, openSessionPath, nil, creds...)
}

type signedInUser struct {
	User struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		InstanceAdmin bool   `json:"instanceAdmin"`
		HasPassword   bool   `json:"hasPassword"`
	} `json:"user"`
	Workspaces []struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	} `json:"workspaces"`
}

func (a *app) signedInUser(t *testing.T, token string) signedInUser {
	t.Helper()
	return decode[signedInUser](t, a.request(t, http.MethodGet, "/api/v1/me", nil, bearer(token)), http.StatusOK)
}

type loginConfig struct {
	LoginOff    bool `json:"loginOff"`
	SignupOpen  bool `json:"signupOpen"`
	FirstSignup bool `json:"firstSignup"`
}

func (a *app) loginConfig(t *testing.T) loginConfig {
	t.Helper()
	return decode[loginConfig](t, a.request(t, http.MethodGet, "/api/v1/auth/config", nil), http.StatusOK)
}

func applyLoginMode(t *testing.T, a *app) error {
	t.Helper()
	var err error
	require.NoError(t, a.container.Invoke(func(accounts auth.Service) { err = accounts.ApplyLoginMode(context.Background()) }))
	return err
}

func TestLoginOff_ANewInstallOpensWithoutAnAccount(t *testing.T) {
	parallel(t)
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		a := newApp(t, selfHosted, backend, withLoginOff)
		assert.Equal(t, loginConfig{LoginOff: true}, a.loginConfig(t))

		opened := decode[tokens](t, a.openSession(t), http.StatusOK)
		me := a.signedInUser(t, opened.AccessToken)
		assert.True(t, me.User.InstanceAdmin)
		assert.False(t, me.User.HasPassword)
		require.Len(t, me.Workspaces, 1)
		assert.Equal(t, "owner", me.Workspaces[0].Role)

		a.accessToken = opened.AccessToken
		a.createMonitor(t, "Router", "router-push-token")

		refreshed := decode[tokens](t, a.request(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": opened.RefreshToken}), http.StatusOK)
		assert.Equal(t, me, a.signedInUser(t, refreshed.AccessToken))

		require.NoError(t, applyLoginMode(t, a), "a restart changes nothing")
		assert.Equal(t, me, a.signedInUser(t, decode[tokens](t, a.openSession(t), http.StatusOK).AccessToken))
	})
}

func TestLoginOff_OnItAnswers404(t *testing.T) {
	a := newAppWithAdmin(t)
	assert.Equal(t, http.StatusNotFound, a.openSession(t).Code)
	assert.False(t, a.loginConfig(t).LoginOff)
}

func TestLoginOff_TheAPIStillNeedsASessionOrAKey(t *testing.T) {
	a := newApp(t, selfHosted, withLoginOff)
	assert.Equal(t, http.StatusUnauthorized, a.request(t, http.MethodGet, "/api/v1/monitors", nil).Code)
}

// The one account of an install is what everyone acts as, and it is the same, password included,
// once login is on again. The sessions nobody signed in for end then.
func TestLoginOff_KeepsTheAccountOfAnExistingInstall(t *testing.T) {
	parallel(t)
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		before := newAppWithAdmin(t, selfHosted, backend)
		owner := before.signedInUser(t, before.accessToken)

		off := newApp(t, selfHosted, backend, onDatabaseOf(before), withLoginOff)
		opened := decode[tokens](t, off.openSession(t), http.StatusOK)
		assert.Equal(t, owner, off.signedInUser(t, opened.AccessToken))
		refreshed := decode[tokens](t, off.request(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": opened.RefreshToken}), http.StatusOK)

		on := newApp(t, selfHosted, backend, onDatabaseOf(before))
		for _, session := range []tokens{opened, refreshed} {
			assert.Equal(t, http.StatusUnauthorized, on.request(t, http.MethodGet, "/api/v1/me", nil, bearer(session.AccessToken)).Code)
			assert.Equal(t, http.StatusUnauthorized, on.request(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": session.RefreshToken}).Code)
		}
		assert.Equal(t, owner, on.signedInUser(t, before.accessToken), "a session someone signed in for stays")
		session := decode[tokens](t, on.login(t, map[string]any{"email": adminEmail, "password": adminPassword}), http.StatusOK)
		assert.Equal(t, owner, on.signedInUser(t, session.AccessToken))
	})
}

// An install that started with login off has no account when login is turned on. The first person to
// sign up gets it, with its monitors.
func TestLoginOff_TheFirstSignupTakesOverOnceLoginIsOn(t *testing.T) {
	parallel(t)
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		off := newApp(t, selfHosted, backend, withLoginOff)
		opened := decode[tokens](t, off.openSession(t), http.StatusOK)
		workspaces := off.signedInUser(t, opened.AccessToken).Workspaces
		off.accessToken = opened.AccessToken
		monitorID := off.createMonitor(t, "Router", "router-push-token")

		on := newApp(t, selfHosted, backend, onDatabaseOf(off))
		assert.Equal(t, loginConfig{SignupOpen: true, FirstSignup: true}, on.loginConfig(t))
		assert.Equal(t, http.StatusUnauthorized, on.request(t, http.MethodGet, "/api/v1/me", nil, bearer(opened.AccessToken)).Code)

		on.registerAdmin(t)
		me := on.signedInUser(t, on.accessToken)
		assert.True(t, me.User.InstanceAdmin)
		assert.Equal(t, workspaces, me.Workspaces)
		assert.Equal(t, http.StatusOK, on.request(t, http.MethodGet, "/api/v1/monitors/"+monitorID, nil, on.asAdmin).Code)
	})
}

// A deletion that was scheduled before login was turned off still happens
func TestLoginOff_OpensAWorkspaceInPlaceOfADeletedOne(t *testing.T) {
	parallel(t)
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		a := newApp(t, selfHosted, backend, withLoginOff)
		require.NoError(t, a.container.Invoke(func(db *bun.DB) error {
			_, err := db.NewDelete().Table("workspaces").Where("1 = 1").Exec(context.Background())
			return err
		}))
		me := a.signedInUser(t, decode[tokens](t, a.openSession(t), http.StatusOK).AccessToken)
		require.Len(t, me.Workspaces, 1)
		assert.Equal(t, "owner", me.Workspaces[0].Role)
	})
}

func TestLoginOff_RefusesAnInstallWithSeveralUsers(t *testing.T) {
	a := newAppWithAdmin(t, selfHosted)
	require.NoError(t, a.container.Invoke(func(users auth.Repository) error {
		_, err := users.Create(context.Background(), &auth.Model{Email: "second@example.com", Password: "x", Active: true})
		return err
	}))
	off := withLoginTurnedOff(t, a)
	assert.ErrorContains(t, off.ApplyLoginMode(context.Background()), "one user")
	_, err := off.OpenSession(context.Background())
	assert.ErrorIs(t, err, auth.ErrSeveralUsers)
}

func TestLoginOff_RefusesADisabledAccount(t *testing.T) {
	a := newAppWithAdmin(t, selfHosted)
	require.NoError(t, a.container.Invoke(func(db *bun.DB) error {
		_, err := db.NewUpdate().Table("users").Set("active = ?", false).Where("email = ?", adminEmail).Exec(context.Background())
		return err
	}))
	assert.ErrorContains(t, withLoginTurnedOff(t, a).ApplyLoginMode(context.Background()), "disabled")
}

// withLoginTurnedOff is the auth service of a's install as a restart with DISABLE_AUTH builds it, for
// an install that must refuse to start
func withLoginTurnedOff(t *testing.T, a *app) auth.Service {
	t.Helper()
	var service auth.Service
	require.NoError(t, a.container.Invoke(func(users auth.Repository, transactor dbtx.Transactor, workspaces workspace.Repository, tokens *auth.TokenMaker, logger *zap.SugaredLogger) {
		service = auth.NewService(users, transactor, workspaces, nil, tokens, nil, logger, auth.WithLoginOff(true))
	}))
	return service
}

// A website whose domain points at the install's private address (DNS rebinding) is one origin with
// it, so only its name tells it from the install's own page
func TestLoginOff_AWebsiteGetsNoSession(t *testing.T) {
	a := newApp(t, selfHosted, withLoginOff)
	for _, origin := range []string{"https://evil.example", "http://evil.example:8383", "null"} {
		w := a.openSession(t, fromOrigin(origin), func(req *http.Request) { req.Host = "evil.example" })
		assert.Equal(t, http.StatusForbidden, w.Code, origin)
		assert.NotContains(t, w.Body.String(), "accessToken")
	}
	for _, origin := range []string{"https://peek.example", "http://192.168.1.5:8383", "http://nas.local"} {
		assert.Equal(t, http.StatusOK, a.openSession(t, fromOrigin(origin)).Code, origin)
	}
	// Another machine's page on the home network may ask, but its browser doesn't show it the answer
	w := a.openSession(t, fromOrigin("http://192.168.1.66"))
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
}

// Nobody has proved to be the owner, so nothing may change the account, or bring in someone who
// would still be there once login is on
func TestLoginOff_TheAccountCannotBeChanged(t *testing.T) {
	a := newAppWithAdmin(t, selfHosted)
	off := newApp(t, selfHosted, onDatabaseOf(a), withLoginOff)
	opened := decode[tokens](t, off.openSession(t), http.StatusOK)
	off.accessToken, off.apiKey = opened.AccessToken, a.apiKey
	id := off.signedInUser(t, opened.AccessToken).User.ID

	const newPassword = "Battery-staple-2"
	for _, c := range []call{
		{"signup", http.MethodPost, "/api/v1/auth/register", map[string]any{"email": "new@example.com", "password": newPassword}},
		{"password", http.MethodPut, "/api/v1/auth/password", map[string]any{"currentPassword": adminPassword, "newPassword": newPassword}},
		{"2FA setup", http.MethodPost, "/api/v1/auth/2fa/setup", map[string]any{"email": adminEmail, "password": adminPassword}},
		{"2FA verify", http.MethodPost, "/api/v1/auth/2fa/verify", map[string]any{"email": adminEmail, "code": "123456"}},
		{"2FA disable", http.MethodPost, "/api/v1/auth/2fa/disable", map[string]any{"email": adminEmail, "password": adminPassword}},
		{"delete account", http.MethodDelete, "/api/v1/auth/me", map[string]any{"password": adminPassword}},
		{"reset link", http.MethodPost, "/api/v1/admin/users/" + id + "/reset-link", nil},
		{"admin disables 2FA", http.MethodPost, "/api/v1/admin/users/" + id + "/disable-2fa", nil},
		{"admin changes a user", http.MethodPatch, "/api/v1/admin/users/" + id, map[string]any{"active": false}},
		{"admin deletes a user", http.MethodDelete, "/api/v1/admin/users/" + id, nil},
		{"invite", http.MethodPost, "/api/v1/workspace/invites", map[string]any{"email": "new@example.com", "role": "owner"}},
		{"revoke an invite", http.MethodDelete, "/api/v1/workspace/invites/" + id, nil},
		{"change a role", http.MethodPatch, "/api/v1/workspace/members/" + id, map[string]any{"role": "member"}},
		{"remove a member", http.MethodDelete, "/api/v1/workspace/members/" + id, nil},
		{"accept an invite", http.MethodPost, "/api/v1/invites/pki_x/accept", nil},
		{"new workspace", http.MethodPost, workspacesPath, map[string]any{"name": "Second"}},
		{"delete the workspace", http.MethodPost, "/api/v1/workspace/deletion", map[string]any{"name": "Main"}},
		{"admin deletes the workspace", http.MethodDelete, "/api/v1/admin/workspaces/" + off.signedInUser(t, opened.AccessToken).Workspaces[0].ID, nil},
	} {
		assert.Equal(t, http.StatusForbidden, off.request(t, c.method, c.path, c.body, off.asAdmin).Code, c.name)
	}
	assert.Equal(t, http.StatusForbidden, off.request(t, http.MethodPost, "/api/v1/workspace/invites", map[string]any{"email": "new@example.com", "role": "admin"}, off.withAPIKey).Code)
}

// The account of a new install has no real address, so nothing offers to send to it
func TestLoginOff_TheMadeAccountGetsNoEmails(t *testing.T) {
	a := newApp(t, selfHosted, withLoginOff, func(cfg *config.Config) {
		cfg.AccountSMTPHost, cfg.AccountSMTPPort, cfg.AccountSMTPFrom = "127.0.0.1", 1, "peekaping@example.com"
	})
	opened := decode[tokens](t, a.openSession(t), http.StatusOK)
	me := decode[struct {
		AccountEmails bool `json:"accountEmails"`
	}](t, a.request(t, http.MethodGet, "/api/v1/me", nil, bearer(opened.AccessToken)), http.StatusOK)
	assert.False(t, me.AccountEmails)
}

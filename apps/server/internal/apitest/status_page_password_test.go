package apitest

import (
	"net/http"
	"strings"
	"testing"

	"peekaping/internal/config"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-41: a password on a status page

const pagePassword = "open sesame"

type protectedPage struct {
	Title             string `json:"title"`
	PasswordProtected bool   `json:"password_protected"`
}

func withUnlockToken(token string) credentials {
	return func(r *http.Request) { r.Header.Set("X-Status-Page-Token", token) }
}

func (a *app) unlock(t *testing.T, slug, password string) string {
	t.Helper()
	return decode[struct {
		Token string `json:"token"`
	}](t, a.request(t, http.MethodPost, statusPagesPath+"/slug/"+slug+"/unlock", map[string]any{"password": password}), http.StatusOK).Token
}

// visitorPaths are the routes that show the page shop, whose domain is status.shop.example
var visitorPaths = []string{
	statusPagesPath + "/slug/shop",
	statusPagesPath + "/domain/status.shop.example",
	statusPagesPath + "/slug/shop/monitors",
	statusPagesPath + "/slug/shop/monitors/homepage",
}

func (a *app) assertVisitor(t *testing.T, status int, creds ...credentials) {
	t.Helper()
	for _, path := range visitorPaths {
		w := a.request(t, http.MethodGet, path, nil, creds...)
		assert.Equal(t, status, w.Code, path)
		if status == http.StatusForbidden {
			assert.JSONEq(t, `{"message":"This status page needs a password","data":null,"error":{"code":"STATUS_PAGE_PASSWORD_REQUIRED","slug":"shop"}}`, w.Body.String(), path)
		}
	}
}

func TestStatusPagePassword_OpensThePageOnlyToThoseWhoHaveIt(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		monitorID := a.createMonitor(t, "Checkout", "checkout-push-token")
		id := a.createSectionedPage(t, "shop", map[string]any{
			"domains": []string{"status.shop.example"}, "monitor_ids": []string{monitorID}, "password": pagePassword,
		})
		a.assertVisitor(t, http.StatusForbidden)
		a.assertVisitor(t, http.StatusForbidden, a.asAdmin)
		for _, forged := range []string{"x", ".", "9999999999.", "9999999999.AAAA"} {
			a.assertVisitor(t, http.StatusForbidden, withUnlockToken(forged))
		}

		w := a.request(t, http.MethodPost, statusPagesPath+"/slug/shop/unlock", map[string]any{"password": "open barley"})
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Contains(t, w.Body.String(), "STATUS_PAGE_PASSWORD_WRONG")

		token := a.unlock(t, "shop", pagePassword)
		a.assertVisitor(t, http.StatusOK, withUnlockToken(token))
		// The expiry is signed too
		a.assertVisitor(t, http.StatusForbidden, withUnlockToken("9"+token))

		// Members read that there is a password, never the password or its hash
		w = a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin)
		assert.True(t, decode[protectedPage](t, w, http.StatusOK).PasswordProtected)
		for _, body := range []string{w.Body.String(), a.request(t, http.MethodGet, statusPagesPath, nil, a.asAdmin).Body.String(),
			a.request(t, http.MethodGet, statusPagesPath+"/slug/shop", nil, withUnlockToken(token)).Body.String()} {
			assert.Contains(t, body, `"password_protected":true`)
			assert.NotContains(t, body, pagePassword)
			assert.NotContains(t, body, "$2a$")
		}

		// Another page's token opens nothing here, though the password is the same
		a.createSectionedPage(t, "blog", map[string]any{"password": pagePassword})
		a.assertVisitor(t, http.StatusForbidden, withUnlockToken(a.unlock(t, "blog", pagePassword)))

		// An update without the field keeps the password, and the visitors who entered it
		a.patchPage(t, id, map[string]any{"title": "Renamed"})
		a.assertVisitor(t, http.StatusForbidden)
		a.assertVisitor(t, http.StatusOK, withUnlockToken(token))

		// A new one asks everyone again
		a.patchPage(t, id, map[string]any{"password": "a new password"})
		a.assertVisitor(t, http.StatusForbidden, withUnlockToken(token))
		a.assertVisitor(t, http.StatusOK, withUnlockToken(a.unlock(t, "shop", "a new password")))

		// An empty one removes it
		a.patchPage(t, id, map[string]any{"password": ""})
		a.assertVisitor(t, http.StatusOK)
		assert.False(t, decode[protectedPage](t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin), http.StatusOK).PasswordProtected)
	})
}

func TestStatusPagePassword_HidesTheBadgesOfMonitorsOnNoOpenPage(t *testing.T) {
	a := newAppWithAdmin(t)
	monitorID := a.createMonitor(t, "Checkout", "checkout-push-token")
	a.createSectionedPage(t, "shop", map[string]any{"monitor_ids": []string{monitorID}, "password": pagePassword})
	for path := range badgePaths(monitorID) {
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodGet, path, nil).Code, path)
	}

	a.createStatusPage(t, statusPage{slug: "open", published: true, monitors: []string{monitorID}})
	for path, title := range badgePaths(monitorID) {
		assertBadge(t, a.request(t, http.MethodGet, path, nil), title)
	}
}

func TestStatusPagePassword_OneItCantHaveIsRefused(t *testing.T) {
	a := newAppWithAdmin(t)
	id := a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword, "domains": []string{"status.shop.example"}})
	for _, password := range []string{"7 chars", "ééééééé", strings.Repeat("a", 73)} {
		a.expectStatus(t, http.StatusBadRequest, []call{
			{"create", http.MethodPost, statusPagesPath, map[string]any{"slug": "other", "title": "Other", "password": password}},
			{"update", http.MethodPatch, statusPagesPath + "/" + id, map[string]any{"title": "Renamed", "password": password}},
		})
	}
	assert.Equal(t, "Status of shop", decode[protectedPage](t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin), http.StatusOK).Title)
	a.unlock(t, "shop", pagePassword)
}

func TestStatusPagePassword_UnlockSaysNothingOfAPageThatIsNotPublished(t *testing.T) {
	a := newAppWithAdmin(t)
	id := a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword})
	a.patchPage(t, id, map[string]any{"published": false})
	for _, slug := range []string{"shop", "missing"} {
		w := a.request(t, http.MethodPost, statusPagesPath+"/slug/"+slug+"/unlock", map[string]any{"password": pagePassword})
		assert.Equal(t, http.StatusNotFound, w.Code, slug)
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodGet, statusPagesPath+"/slug/"+slug, nil).Code, slug)
	}
}

func TestStatusPagePassword_GuessingLocksTheAddressOutOfThatPage(t *testing.T) {
	a := newAppWithAdmin(t, func(cfg *config.Config) { cfg.BruteforceMaxAttempts = 3 })
	a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword})
	a.createSectionedPage(t, "blog", map[string]any{"password": pagePassword})
	guess := func(password string, creds ...credentials) int {
		return a.request(t, http.MethodPost, statusPagesPath+"/slug/shop/unlock", map[string]any{"password": password}, creds...).Code
	}
	for range 3 {
		assert.Equal(t, http.StatusForbidden, guess("wrong password"))
	}
	w := a.request(t, http.MethodPost, statusPagesPath+"/slug/shop/unlock", map[string]any{"password": pagePassword})
	assert.Equal(t, http.StatusTooManyRequests, w.Code, "locked even with the right password")
	assert.NotEmpty(t, w.Header().Get("Retry-After"))

	assert.Equal(t, http.StatusOK, guess(pagePassword, func(r *http.Request) { r.RemoteAddr = "198.51.100.7:4000" }), "another visitor is not locked out")
	a.unlock(t, "blog", pagePassword)
}

func TestWorkspaceImport_KeepsThePasswordOfAStatusPage(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword})
	exported := a.exportDocument(t, a.asAdmin)
	require.Len(t, exported.StatusPages, 1)
	require.NotEmpty(t, exported.StatusPages[0].PasswordHash)

	doc := docOf()
	page := docPage("p1", "copy")
	page.Published = true
	doc.StatusPages = []workspaceport.StatusPage{page}
	for _, hash := range []string{pagePassword, "$2a$31$" + exported.StatusPages[0].PasswordHash[7:]} {
		doc.StatusPages[0].PasswordHash = hash
		assertProblem(t, problemMessages(a.refused(t, doc, target.owner)), "statusPage", "p1", "passwordHash must be a bcrypt hash")
	}

	doc.StatusPages[0].PasswordHash = exported.StatusPages[0].PasswordHash
	a.imported(t, doc, target.owner)
	assert.Equal(t, http.StatusForbidden, a.request(t, http.MethodGet, statusPagesPath+"/slug/copy", nil).Code)
	token := a.unlock(t, "copy", pagePassword)
	assert.Equal(t, http.StatusOK, a.request(t, http.MethodGet, statusPagesPath+"/slug/copy", nil, withUnlockToken(token)).Code)
}

func TestStatusPagePassword_UnlockRefusesABodyOverItsLimit(t *testing.T) {
	a := newAppWithAdmin(t)
	a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword})
	body := map[string]any{"password": strings.Repeat("a", 5<<10)}
	for name, length := range map[string]credentials{
		"declared length": func(*http.Request) {},
		"unknown length":  func(r *http.Request) { r.ContentLength = -1 },
	} {
		w := a.request(t, http.MethodPost, statusPagesPath+"/slug/shop/unlock", body, length)
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code, name)
	}
}

func TestStatusPagePassword_NoCacheKeepsAnUnlockedPage(t *testing.T) {
	a := newAppWithAdmin(t)
	a.createSectionedPage(t, "shop", map[string]any{"password": pagePassword, "domains": []string{"status.shop.example"}})
	token := a.unlock(t, "shop", pagePassword)
	for _, path := range visitorPaths {
		locked := a.request(t, http.MethodGet, path, nil)
		assert.Contains(t, locked.Header().Values("Vary"), "X-Status-Page-Token", path)
		unlocked := a.request(t, http.MethodGet, path, nil, withUnlockToken(token))
		assert.Equal(t, http.StatusOK, unlocked.Code, path)
		assert.Contains(t, unlocked.Header().Values("Vary"), "X-Status-Page-Token", path)
		assert.Equal(t, "no-store", unlocked.Header().Get("Cache-Control"), path)
	}
}

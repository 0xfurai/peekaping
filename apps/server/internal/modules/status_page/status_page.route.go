package status_page

import (
	"net/http"
	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/bruteforce"
	"peekaping/internal/modules/middleware"
)

type Route struct {
	controller *Controller
	middleware *middleware.AuthChain
	// unlockGuard locks out a client address that keeps getting a page's password wrong
	unlockGuard *bruteforce.StatusPageGuard
}

// maxUnlockBody is the most an unlock request may send, 4 KiB: it is a password
const maxUnlockBody = 4 << 10

func NewRoute(controller *Controller, middleware *middleware.AuthChain, unlockGuard *bruteforce.StatusPageGuard) *Route {
	return &Route{
		controller:  controller,
		middleware:  middleware,
		unlockGuard: unlockGuard,
	}
}

// unavailableNote is what a public route says of the 503 it answers for a suspended workspace
const unavailableNote = "Answers 503 with the code STATUS_PAGE_UNAVAILABLE and the message \"This status page is unavailable\" when the page is published and its workspace is suspended, whether by an instance admin, while it waits for its owner to verify their email address, or because its owner scheduled its deletion. It does not say which, and a page that is not published is still 404."

// passwordNote is what a public route says of the 403 it answers for a page with a password
const passwordNote = " A page with a password answers 403 with the code STATUS_PAGE_PASSWORD_REQUIRED and its slug, unless X-Status-Page-Token has the token of POST /status-pages/slug/{slug}/unlock."

// uncachedWithToken keeps a proxy's cache from serving a page with a password, which one visitor
// unlocked, to another
func uncachedWithToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", UnlockTokenHeader)
		if unlockTokenOf(r) != "" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (r *Route) ConnectRoute(rg *httpx.Router, controller *Controller) {
	// Public routes
	sp := rg.Group("status-pages")
	// A public page of a suspended workspace answers 503 and says nothing of why (PP-372). Each
	// operation gets a map of its own: registering one adds its 200 to the map, and a shared map
	// would give every later operation the first one's 200.
	unavailable := func() map[string]*httpx.Response {
		return map[string]*httpx.Response{"503": httpx.ErrorResponse[UnavailableResponse](), "403": httpx.ErrorResponse[PasswordResponse]()}
	}
	httpx.Register(sp, "GET", "/slug/{slug}", httpx.Operation{Summary: "Get a status page by slug", Description: unavailableNote + passwordNote, Responses: unavailable(), Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError, http.StatusNotFound}}, r.controller.FindBySlug, uncachedWithToken)
	httpx.Register(sp, "GET", "/domain/{domain}", httpx.Operation{Summary: "Get a status page by domain name", Description: unavailableNote + passwordNote, Responses: unavailable(), Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError, http.StatusNotFound}}, r.controller.FindByDomain, uncachedWithToken)
	httpx.Register(sp, "GET", "/slug/{slug}/monitors", httpx.Operation{Summary: "Get monitors for a status page by slug with heartbeats and uptime", Description: unavailableNote + passwordNote, Responses: unavailable(), Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError, http.StatusNotFound}}, r.controller.GetMonitorsBySlug, uncachedWithToken)
	httpx.Register(sp, "GET", "/slug/{slug}/monitors/homepage", httpx.Operation{Summary: "Get monitors for a status page by slug for homepage", Description: unavailableNote + passwordNote, Responses: unavailable(), Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError, http.StatusNotFound}}, r.controller.GetMonitorsBySlugForHomepage, uncachedWithToken)

	unlockResponses := unavailable()
	unlockResponses["429"] = httpx.ErrorResponse[bruteforce.BlockResponse]()
	unlockResponses["429"].Headers = []httpx.Header{httpx.IntHeader("Retry-After", "Seconds until the lockout expires.")}
	httpx.Register(sp, "POST", "/slug/{slug}/unlock", httpx.Operation{Summary: "Unlock a status page with its password", Description: "Answers a token that reads the page for 30 days, or until its password changes, sent as X-Status-Page-Token. A wrong password answers 403 with the code STATUS_PAGE_PASSWORD_WRONG, and a client address that keeps getting it wrong is locked out of the page for a while (429), by the settings of the login lockout.", Responses: unlockResponses, Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError}}, r.controller.Unlock, httpx.LimitBody(maxUnlockBody), r.unlockGuard.Middleware())

	// Caddy asks this before it gets a certificate for a host (PP-332). It is registered beside the
	// other literal paths, which win over /{id} below, and answers only yes or no.
	httpx.Register(sp, "GET", "/tls-ask", httpx.Operation{Summary: "Ask whether a host may get a certificate", Description: "For Caddy's on_demand_tls ask option: 200 with no body when the domain is on a status page's custom domain list, published or not, and 404 when it is not. With VERIFY_CUSTOM_DOMAINS on, a domain on the list must also be verified, and a pending one answers 404. The domain is compared in lower case and without a trailing dot. It reveals nothing beyond yes or no.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError, http.StatusNotFound}}, r.controller.TLSAsk)

	sp.Use(r.middleware.WorkspaceAuth())
	sp.DocumentWorkspace()
	{
		httpx.Register(sp, "POST", "", httpx.Operation{Summary: "Create a new status page", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants2[DomainErrorResponse, SlugErrorResponse](), "403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"status_page"}, DefaultStatus: http.StatusCreated, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusInternalServerError, http.StatusUnauthorized}}, r.controller.Create)
		httpx.Register(sp, "GET", "", httpx.Operation{Summary: "Get all status pages", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusUnauthorized}}, r.controller.FindAll)
		httpx.Register(sp, "GET", "/{id}", httpx.Operation{Summary: "Get a status page by ID", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.FindByID)
		httpx.Register(sp, "PATCH", "/{id}", httpx.Operation{Summary: "Update a status page", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants2[DomainErrorResponse, SlugErrorResponse](), "403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusBadRequest, http.StatusForbidden, http.StatusInternalServerError, http.StatusUnauthorized}}, r.controller.Update)
		httpx.Register(sp, "DELETE", "/{id}", httpx.Operation{Summary: "Delete a status page", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusUnauthorized}}, r.controller.Delete)
		// The domains of a page are under /domains/{id}, not /{id}/domains: net/http refuses that
		// pattern beside the public /slug/{slug} and /domain/{domain}, which it can't tell apart.
		httpx.Register(sp, "GET", "/domains/{id}", httpx.Operation{Summary: "Get the custom domains of a status page with their verification state", Description: "Each domain's state (verified or pending), when it was last checked, when its records went missing (failingSince), when a pending domain is removed from the page (removeAt) and the DNS records that verify it: a TXT record, or a CNAME to the install (null when the install has no host to point at). verificationRequired says whether a pending domain is held back from serving (VERIFY_CUSTOM_DOMAINS). Any member of the workspace may ask.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.FindDomains)
		httpx.Register(sp, "POST", "/domains/{id}/{domain}/verify", httpx.Operation{Summary: "Check a custom domain's DNS records now", Description: "Looks up the domain's TXT record and CNAME right away, whether verification is on or not, and answers the domain's state after the check. Answers 404 when the page is not in the workspace or does not list the domain. A check never removes a domain: one that stayed pending for 7 days is removed by the scheduled check.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.VerifyDomain)
		// Under /incidents/{id} for the same reason
		httpx.Register(sp, "GET", "/incidents/{id}", httpx.Operation{Summary: "Get the incidents of a status page", Description: "Every incident of the page: the open ones first, then the resolved ones, each newest first.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.FindIncidents)
		httpx.Register(sp, "POST", "/incidents/{id}", httpx.Operation{Summary: "Post an incident on a status page", Description: "The public page shows the incident at its top until it is resolved.", Tags: []string{"status_page"}, DefaultStatus: http.StatusCreated, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.CreateIncident)
		httpx.Register(sp, "PATCH", "/incidents/{id}/{incidentId}", httpx.Operation{Summary: "Update an incident of a status page", Description: "Changes the fields it is given. resolved takes the incident off the public page, or puts it back.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusBadRequest, http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.UpdateIncident)
		httpx.Register(sp, "DELETE", "/incidents/{id}/{incidentId}", httpx.Operation{Summary: "Delete an incident of a status page", Description: "Deletes the incident for good. Resolve it instead to keep it.", Tags: []string{"status_page"}, DefaultStatus: http.StatusOK, Security: httpx.SharedAuth, Errors: []int{http.StatusInternalServerError, http.StatusNotFound, http.StatusUnauthorized}}, r.controller.DeleteIncident)
	}
}

package auth

import (
	"net/http"
	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/modules/bruteforce"
)

// maxLoginBody is the most a login request may send, 64 KiB: a login is an email and a password.
const maxLoginBody = 64 << 10

type Route struct {
	controller      *Controller
	middleware      *MiddlewareProvider
	bruteforceGuard *bruteforce.Guard
	accountGuard    *bruteforce.AccountGuard
}

func NewRoute(
	controller *Controller,
	middleware *MiddlewareProvider,
	bruteforceGuard *bruteforce.Guard,
	accountGuard *bruteforce.AccountGuard,
) *Route {
	return &Route{
		controller,
		middleware,
		bruteforceGuard,
		accountGuard,
	}
}

func (r *Route) ConnectRoute(router *httpx.Router, controller *Controller) {
	auth := router.Group("/auth")
	lockout := httpx.ErrorResponse[bruteforce.BlockResponse]()
	lockout.Headers = []httpx.Header{httpx.IntHeader("Retry-After", "Seconds until the login lockout expires.")}
	httpx.Register(auth, "POST", "/register", httpx.Operation{Summary: "Register new admin", Description: "Who may register depends on SIGNUP_MODE. In invite mode (the default) it creates the install's first user, who is its instance admin and the owner of its first workspace, and refuses once the install has a user (400). In open mode anyone may register: it creates the user and a workspace of their own, \"My workspace\", that they own. Only the install's very first user is an instance admin. The new workspace is suspended until the user verifies their email address (GET /me says so), and the verification email is sent. In open mode a client address may register 5 times an hour (429), an email that has an account is refused (409), and when the install uses Cloudflare Turnstile the body needs turnstileToken, which the server checks: a missing, refused or unchecked answer is 400. With inviteToken, the token of an invite link, it creates the user the invite names instead: they join the inviting workspace with the invite's role, get no workspace of their own and no instance admin flag. The email must be the invited one (403), and the invite must exist (404) and not be used, expired or revoked (410). An email that has an account already is refused (409): sign in and accept the invite. A workspace that has as many members as its limit refuses it (403 LIMIT_REACHED, limit members), and no account is made.", Responses: map[string]*httpx.Response{"403": httpx.ErrorVariants[limits.ReachedResponse]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusCreated, Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.Register)

	// Two lockouts guard the login. The body limit comes first, so that no guard reads more than
	// a login needs and a body over it is refused with 413 before the handler sees it. The address
	// guard is next, so a request it blocks doesn't count against the account. The account guard
	// counts failures whatever the address.
	httpx.Register(auth, "POST", "/login", httpx.Operation{Summary: "Login admin", Description: "Refused with 403 while passwords are turned off (DISABLE_PASSWORD_LOGIN).", Responses: map[string]*httpx.Response{"429": lockout}, Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests}}, controller.Login, httpx.LimitBody(maxLoginBody), r.bruteforceGuard.Middleware(), r.accountGuard.Middleware())

	httpx.Register(auth, "POST", "/refresh", httpx.Operation{Summary: "Refresh access token", Description: "Refuses a refresh token issued before the user's last password change or password reset.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized}}, controller.RefreshToken)

	// Account emails. They are public: a visitor who forgot the password has no session, and a
	// link in an email is authenticated by its token.
	httpx.Register(auth, "GET", "/config", httpx.Operation{Summary: "Get the install's account email setting", Description: "Whether the install sends account emails (a password reset link, an email verification link and emailed invites): accountEmails is true when ACCOUNT_SMTP_HOST is set. When it is false the app offers none of them. signupMode is SIGNUP_MODE (invite or open), signupOpen is whether to offer a sign-up form (always in open mode, and in invite mode while the install has no user), firstSignup is whether the install has no user yet in either mode (the next signup becomes its instance admin), and turnstileSiteKey is the public key of the Turnstile widget that open signup shows, or null.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusInternalServerError}}, controller.AuthConfig)
	httpx.Register(auth, "POST", "/forgot-password", httpx.Operation{Summary: "Ask for a password reset link", Description: "Emails a single-use link that resets the password and expires in one hour, if an account has the email. The answer is 202 with the same body whether it does or not, so it does not tell which addresses have accounts. At most 5 emails per hour go to one address (the request is answered the same and sends nothing past that), and a client address that asks more than 20 times an hour gets 429. 404 when the install sends no account emails.", Tags: []string{"auth"}, DefaultStatus: http.StatusAccepted, Errors: []int{http.StatusBadRequest, http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.ForgotPassword, httpx.LimitBody(maxLoginBody))
	httpx.Register(auth, "POST", "/reset-password", httpx.Operation{Summary: "Reset the password with a reset link's token", Description: "Sets the new password (the signup rules apply), marks the token used and ends every session of the user: refresh tokens and access tokens issued before are refused. The user's other unused reset links stop working. A token that is unknown, used or expired answers 400. At most 20 requests per hour from one client address; more answer 429.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.ResetPassword, httpx.LimitBody(maxLoginBody))
	httpx.Register(auth, "POST", "/verify-email", httpx.Operation{Summary: "Verify an email address with a verification link's token", Description: "Records that the account's address was verified and marks the token used. A token that is unknown, used or expired answers 400. At most 20 requests per hour from one client address; more answer 429.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.VerifyEmail, httpx.LimitBody(maxLoginBody))

	// SSO. Public, as the login is: the provider authenticates the visitor.
	httpx.Register(auth, "POST", "/sso/start", httpx.Operation{Summary: "Start an SSO sign-in", Description: "Returns the address of the OpenID Connect provider's sign-in page (OIDC_ISSUER_URL) and a flow token that the browser keeps and sends with the code the provider returns to /sso/callback of the web app. 404 when SSO is not set up, and 502 SSO_UNAVAILABLE when the provider can't be reached.", Responses: map[string]*httpx.Response{"502": httpx.ErrorResponse[SSOErrorResponse]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway}}, controller.StartSSO)
	httpx.Register(auth, "POST", "/sso/callback", httpx.Operation{Summary: "Finish an SSO sign-in", Description: "Spends the code the provider returned with. It signs in the account linked to the provider's user, else links the account with the same email address, which the provider must say is verified (or OIDC_TRUST_EMAIL is on). Someone without an account gets one when inviteToken names them, when they are the install's first user, when signup is open, or with OIDC_AUTO_CREATE_USERS, which makes them a member of the install's first workspace; otherwise they are refused (403 SSO_NO_ACCOUNT). An account with 2FA on gets no session yet: login is null, and twoFaToken goes to /auth/sso/2fa with its code. An invite is refused as at /auth/register.", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants[SSOErrorResponse](), "403": httpx.ErrorVariants2[SSOErrorResponse, limits.ReachedResponse](), "502": httpx.ErrorResponse[SSOErrorResponse]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusGone, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway}}, controller.FinishSSO, httpx.LimitBody(maxLoginBody))
	httpx.Register(auth, "POST", "/sso/2fa", httpx.Operation{Summary: "Finish an SSO sign-in with a 2FA code", Description: "Signs in an account with 2FA on, with the twoFaToken of /auth/sso/callback and the account's code. An account may be tried with 10 codes in 10 minutes (429).", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants[SSOErrorResponse](), "403": httpx.ErrorResponse[SSOErrorResponse]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.FinishSSOTwoFA, httpx.LimitBody(maxLoginBody))

	// Login off. Public by design: DISABLE_AUTH says that whoever reaches the server may use it.
	httpx.Register(auth, "POST", "/open-session", httpx.Operation{Summary: "Open a session while login is off", Description: "Signs in the install's one user without credentials. Only with DISABLE_AUTH=true: 404 otherwise. A page on a public domain name gets a session only if that is the domain of CLIENT_URL or listed in CORS_ORIGINS (403), so that a website can't reach the install through a visitor's browser. The session ends once login is on again.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Errors: []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError}}, controller.OpenSession)

	auth.Use(r.middleware.Auth())
	// What changes the account needs its owner, and while login is off nobody has proved to be them
	accounts := r.middleware.WithLogin()
	httpx.Register(auth, "POST", "/2fa/setup", httpx.Operation{Summary: "Enable 2FA (TOTP) for user", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden}}, controller.SetupTwoFA, accounts)
	httpx.Register(auth, "POST", "/2fa/verify", httpx.Operation{Summary: "Verify 2FA (TOTP) code for user", Responses: map[string]*httpx.Response{"400": httpx.ErrorVariants[TwoFAVerifyResponseDto]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden}}, controller.VerifyTwoFA, accounts)
	httpx.Register(auth, "POST", "/2fa/disable", httpx.Operation{Summary: "Disable 2FA (TOTP) for user", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden}}, controller.DisableTwoFA, accounts)
	httpx.Register(auth, "PUT", "/password", httpx.Operation{Summary: "Update user password", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusBadRequest, http.StatusInternalServerError}}, controller.UpdatePassword, accounts)

	httpx.Register(auth, "DELETE", "/me", httpx.Operation{Summary: "Delete the signed-in user's own account", Description: "The body holds the user's password (400 when it is wrong). The user, their memberships and their sessions are gone at once; the workspaces stay, and so does every other member's account. It is refused (409) for the last instance admin, with a message, and while the user is the only owner of a workspace that is not scheduled for deletion: that answer is {\"error\":{\"code\":\"LAST_OWNER\",\"workspaces\":[{\"id\",\"name\"}]}}, listing those workspaces. Make another member an owner or schedule the workspace's deletion first. An API key is refused (401).", Responses: map[string]*httpx.Response{"409": httpx.ErrorVariants[LastOwnerErrorResponse]()}, Tags: []string{"auth"}, DefaultStatus: http.StatusNoContent, Security: httpx.JWTOnly, Errors: []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusInternalServerError}}, controller.DeleteAccount, accounts)

	httpx.Register(auth, "POST", "/verify-email/resend", httpx.Operation{Summary: "Send the verification link again", Description: "Emails the signed-in user a new verification link; the earlier ones stop working. 409 when the address is verified already, 404 when the install sends no account emails, and 429 past 5 requests per hour for the address or 20 per client address.", Tags: []string{"auth"}, DefaultStatus: http.StatusAccepted, Security: httpx.JWTOnly, Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict, http.StatusTooManyRequests, http.StatusInternalServerError}}, controller.ResendVerification)

	// The signed-in user and their workspaces. It is not a workspace route: it names no workspace,
	// so that a user in none can still read it.
	me := router.Group("/me")
	me.Use(r.middleware.Auth())
	httpx.Register(me, "GET", "", httpx.Operation{Summary: "Get the signed-in user and their workspaces", Description: "The user, the workspaces they are a member of with their role in each, and the default workspace: the one they joined first, which a request without X-Workspace-ID runs in. A user in no workspace gets an empty list and a null default.", Tags: []string{"auth"}, DefaultStatus: http.StatusOK, Security: httpx.JWTOnly, Errors: []int{http.StatusUnauthorized, http.StatusInternalServerError}}, controller.Me)
}

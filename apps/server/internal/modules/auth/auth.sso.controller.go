package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"peekaping/internal/httpx"
	"peekaping/internal/limits"
	"peekaping/internal/utils"
)

// maxSSORequestsPerClient is the most SSO requests per hour from one client address to each route. It
// is generous: behind a proxy that TRUSTED_PROXIES doesn't name, a whole office is one client.
const maxSSORequestsPerClient = 300

// SSOErrorCode says why an SSO sign-in was refused, for the web app to word
type SSOErrorCode string

const (
	SSOUnavailable       SSOErrorCode = "SSO_UNAVAILABLE"
	SSOExpired           SSOErrorCode = "SSO_EXPIRED"
	SSORefused           SSOErrorCode = "SSO_REFUSED"
	SSONoEmail           SSOErrorCode = "SSO_NO_EMAIL"
	SSOEmailUnverified   SSOErrorCode = "SSO_EMAIL_UNVERIFIED"
	SSONoAccount         SSOErrorCode = "SSO_NO_ACCOUNT"
	SSOAccountUnverified SSOErrorCode = "SSO_ACCOUNT_UNVERIFIED"
	SSOAccountDisabled   SSOErrorCode = "SSO_ACCOUNT_DISABLED"
	SSOWrongCode         SSOErrorCode = "SSO_WRONG_CODE"
)

// SSOErrorResponse is a refused SSO sign-in
type SSOErrorResponse struct {
	Message string       `json:"message"`
	Data    httpx.Null   `json:"data"`
	Error   SSOErrorBody `json:"error"`
}

type SSOErrorBody struct {
	Code SSOErrorCode `json:"code" enum:"SSO_UNAVAILABLE,SSO_EXPIRED,SSO_REFUSED,SSO_NO_EMAIL,SSO_EMAIL_UNVERIFIED,SSO_NO_ACCOUNT,SSO_ACCOUNT_UNVERIFIED,SSO_ACCOUNT_DISABLED,SSO_WRONG_CODE"`
}

// ssoRefusals are the answers to the refusals of an SSO sign-in
var ssoRefusals = []struct {
	err    error
	status int
	code   SSOErrorCode
}{
	{ErrSSOUnavailable, http.StatusBadGateway, SSOUnavailable},
	{ErrSSOExpired, http.StatusBadRequest, SSOExpired},
	{ErrSSORefused, http.StatusBadRequest, SSORefused},
	{ErrSSONoEmail, http.StatusForbidden, SSONoEmail},
	{ErrSSOEmailUnverified, http.StatusForbidden, SSOEmailUnverified},
	{ErrSSONoAccount, http.StatusForbidden, SSONoAccount},
	{ErrSSOAccountUnverified, http.StatusForbidden, SSOAccountUnverified},
	{ErrAccountDisabled, http.StatusForbidden, SSOAccountDisabled},
	{ErrWrongTwoFACode, http.StatusBadRequest, SSOWrongCode},
}

// StartSSO begins a sign-in at the provider
func (c *Controller) StartSSO(ctx context.Context, input *StartSSOInput) (*httpx.Output[utils.ApiResponse[*StartSSOResponse]], error) {
	if allowed, retryAfter := c.ssoStartByIP.Allow(c.clientKey(input.Request)); !allowed {
		return nil, tooManyRequests(retryAfter)
	}
	flow, err := c.oidc.Start(ctx)
	if err != nil {
		return nil, c.ssoFailure(err)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("SSO sign-in started", &StartSSOResponse{
		AuthorizationURL: flow.AuthorizationURL, Flow: flow.Token,
	}))
}

// FinishSSO signs in the user the provider returned with
func (c *Controller) FinishSSO(ctx context.Context, input *FinishSSOInput) (*httpx.Output[utils.ApiResponse[*FinishSSOResponse]], error) {
	if allowed, retryAfter := c.ssoFinishByIP.Allow(c.clientKey(input.Request)); !allowed {
		return nil, tooManyRequests(retryAfter)
	}
	dto, err := input.Decode()
	if err == nil {
		err = c.validateWithDetails(dto)
	}
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(err.Error()))
	}
	identity, err := c.oidc.Finish(ctx, dto.Flow, dto.State, dto.Code)
	if err != nil {
		return nil, c.ssoFailure(err)
	}
	result, err := c.service.SignInWithSSO(ctx, *identity, SSOSignup{
		InviteToken: dto.InviteToken,
		AdmitOpen:   func() (bool, time.Duration) { return c.signup.AdmitSSO(c.clientKey(input.Request)) },
	})
	if err != nil {
		return nil, c.ssoFailure(err)
	}
	response := &FinishSSOResponse{Login: result.Login}
	if result.TwoFAToken != "" {
		response.TwoFAToken = &result.TwoFAToken
		return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("2FA code required", response))
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("Login successful", response))
}

// FinishSSOTwoFA signs in an account with 2FA on, once its code is right
func (c *Controller) FinishSSOTwoFA(ctx context.Context, input *FinishSSOTwoFAInput) (*httpx.Output[utils.ApiResponse[*LoginResponse]], error) {
	if allowed, retryAfter := c.ssoFinishByIP.Allow(c.clientKey(input.Request)); !allowed {
		return nil, tooManyRequests(retryAfter)
	}
	dto, err := input.Decode()
	if err == nil {
		err = c.validateWithDetails(dto)
	}
	if err != nil {
		return nil, httpx.Fail(http.StatusBadRequest, utils.NewFailResponse(err.Error()))
	}
	login, err := c.service.FinishSSOTwoFA(ctx, dto.TwoFAToken, dto.Code)
	if err != nil {
		return nil, c.ssoFailure(err)
	}
	return httpx.Reply(http.StatusOK, utils.NewSuccessResponse("Login successful", login))
}

// ssoFailure answers the error of an SSO sign-in
func (c *Controller) ssoFailure(err error) error {
	if errors.Is(err, ErrSSOOff) {
		return httpx.Fail(http.StatusNotFound, utils.NewFailResponse(err.Error()))
	}
	var tooOften *tooOftenError
	if errors.As(err, &tooOften) {
		return tooManyRequests(tooOften.retryAfter)
	}
	for _, refusal := range ssoRefusals {
		if errors.Is(err, refusal.err) {
			c.logger.Infow("An SSO sign-in was refused", "code", refusal.code)
			return httpx.Fail(refusal.status, SSOErrorResponse{Message: refusal.err.Error(), Error: SSOErrorBody{Code: refusal.code}})
		}
	}
	var reached *limits.ReachedError
	if errors.As(err, &reached) {
		c.logger.Infow("An SSO sign-in was refused: the workspace has reached its members limit")
		return limits.Fail(reached)
	}
	if answer := c.inviteFailure(err); answer != nil {
		return answer
	}
	c.logger.Errorw("Failed to sign in with SSO", "error", err)
	return httpx.Fail(http.StatusInternalServerError, utils.NewFailResponse("Internal server error"))
}

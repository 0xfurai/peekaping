package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"peekaping/internal/httpx"
	"peekaping/internal/utils"
)

// OpenOwnerEmail is the address of the account that a new install gets when login is off from the
// start. The .invalid domain can't exist (RFC 2606), so nobody owns the address.
const OpenOwnerEmail = "owner@peekaping.invalid"

var (
	// ErrLoginOff is for what needs an account while login is off. It answers 403.
	ErrLoginOff = errors.New("login is turned off on this server (DISABLE_AUTH), so accounts can't be used or changed")
	// ErrLoginOn is for an open session while login is on. It answers 404.
	ErrLoginOn = errors.New("login is on: sign in")
	// ErrSeveralUsers is for an install with more than one user where login being off allows one
	ErrSeveralUsers = errors.New("the install has more than one user")
)

// WithLoginOff turns login off, as DISABLE_AUTH does
func WithLoginOff(off bool) ServiceOption {
	return func(s *ServiceImpl) { s.loginOff = off }
}

// ApplyLoginMode prepares the install for DISABLE_AUTH. With login off it needs exactly one user,
// whom every visitor acts as: a new install gets one without a password, and an install with more
// than one refuses to start. With login on, the account made that way is deleted again. The install
// then has records and no user, so the first signup owns them, as on an install that was upgraded.
func (s *ServiceImpl) ApplyLoginMode(ctx context.Context) error {
	if !s.loginOff {
		deleted, err := s.repo.DeleteOpenOwner(ctx)
		if err != nil {
			return fmt.Errorf("failed to turn login on again: %w", err)
		}
		if deleted {
			s.logger.Warn("Login is on again, and this install has no account yet. Open Peekaping and create one now: the first person to sign up owns everything in it")
		}
		return nil
	}

	user, err := s.openOwner(ctx)
	if errors.Is(err, ErrSeveralUsers) {
		return errors.New("DISABLE_AUTH=true needs an install with one user, and this one has more. Delete the others in Admin → Users first, or unset DISABLE_AUTH")
	}
	if err != nil {
		return fmt.Errorf("failed to prepare the install for DISABLE_AUTH=true: %w", err)
	}
	if !user.Active {
		return errors.New("DISABLE_AUTH=true needs an active account, and the install's only one is disabled")
	}
	s.logger.Warn("LOGIN IS OFF (DISABLE_AUTH=true). Anyone who can reach this server's address has full control of Peekaping, saved secrets included. Never expose it to the internet")
	return nil
}

// openOwner is the install's one user, made if there is none, with a workspace to act in
func (s *ServiceImpl) openOwner(ctx context.Context) (*Model, error) {
	user, err := s.repo.FindOnly(ctx)
	if err != nil {
		return nil, err
	}
	if user == nil {
		user, err = s.createOpenOwner(ctx)
		if errors.Is(err, ErrAdminExists) {
			// Another api replica that starts at the same time made the account
			return s.repo.FindOnly(ctx)
		}
		return user, err
	}
	return user, s.ensureWorkspace(ctx, user.ID)
}

// ensureWorkspace gives the install's one user a workspace to act in when they have none, as after
// the scheduled deletion of their only one
func (s *ServiceImpl) ensureWorkspace(ctx context.Context, userID string) error {
	places, err := s.workspaces.ListMemberships(ctx, userID)
	if err != nil || len(places) > 0 {
		return err
	}
	return s.transactor.WithTx(ctx, func(ctx context.Context) error {
		if err := s.repo.LockFirst(ctx); err != nil {
			return err
		}
		// Another api replica may have done it before this one got the lock
		places, err := s.workspaces.ListMemberships(ctx, userID)
		if err != nil || len(places) > 0 {
			return err
		}
		return s.joinFirstWorkspace(ctx, userID, false)
	})
}

func (s *ServiceImpl) createOpenOwner(ctx context.Context) (*Model, error) {
	now := time.Now().UTC()
	// No password: nothing hashes to an empty string, so no password signs in to the account
	user := &Model{Email: OpenOwnerEmail, Active: true, CreatedAt: now, UpdatedAt: now}
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		created, err := s.repo.CreateFirst(ctx, user)
		if err != nil {
			return err
		}
		user = created
		return s.joinFirstWorkspace(ctx, user.ID, false)
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (s *ServiceImpl) OpenSession(ctx context.Context) (*LoginResponse, error) {
	if !s.loginOff {
		return nil, ErrLoginOn
	}
	user, err := s.repo.FindOnly(ctx)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}
	if err := s.ensureWorkspace(ctx, user.ID); err != nil {
		return nil, err
	}
	s.recordLogin(ctx, user)
	began := time.Now().UTC()
	accessToken, err := s.tokenMaker.accessToken(ctx, user, began, true)
	if err != nil {
		return nil, err
	}
	refreshToken, err := s.tokenMaker.refreshToken(ctx, user, began, true)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{AccessToken: accessToken, RefreshToken: refreshToken, User: user}, nil
}

// OpenSession answers with a session of the install's one user while login is off. A website can
// point its own domain name at a private address (DNS rebinding), and the browser then takes the
// install for a part of that website, so CORS doesn't stop it. The name still shows in the Origin
// header, which a browser sends with every POST.
func (c *Controller) OpenSession(ctx context.Context, input *OpenSessionInput) (*httpx.Output[utils.ApiResponse[*LoginResponse]], error) {
	if origin := input.Request.Header.Get("Origin"); origin != "" && !c.origins.AllowsLocalOrListed(origin) {
		c.logger.Warnw("An open session was refused: the page's address is neither local nor allowed. If it is yours, set CLIENT_URL to it or add it to CORS_ORIGINS", "origin", origin)
		return nil, httpx.Fail(http.StatusForbidden, utils.NewFailResponse("This address is not allowed while login is off: set CLIENT_URL to it or add it to CORS_ORIGINS"))
	}
	response, err := c.service.OpenSession(ctx)
	if errors.Is(err, ErrLoginOn) {
		return nil, httpx.Fail(http.StatusNotFound, utils.NewFailResponse(err.Error()))
	}
	if err != nil {
		c.logger.Errorw("Failed to open a session while login is off", "error", err)
		return nil, httpx.Fail(http.StatusInternalServerError, utils.NewFailResponse("Internal server error"))
	}
	out, err := httpx.Reply(http.StatusOK, utils.NewSuccessResponse("Session opened", response))
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	out.CacheControl = &noStore
	return out, nil
}

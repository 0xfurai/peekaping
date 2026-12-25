package auth

import (
	"context"
	"errors"
	"time"

	"peekaping/internal/dbtx"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/ratelimit"
	"peekaping/internal/validation"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// ssoTwoFAPurpose is what the key of the tokens between SSO and the 2FA code is derived for
	ssoTwoFAPurpose = "sso-2fa"
	// ssoTwoFALifetime is how long someone may take to enter their 2FA code after SSO
	ssoTwoFALifetime = 5 * time.Minute
	// maxSSOTwoFAAttempts is how many codes one account may be tried with per ssoTwoFAWindow
	maxSSOTwoFAAttempts = 10
	ssoTwoFAWindow      = 10 * time.Minute
)

var (
	// ErrPasswordLoginOff is for a sign-in or a signup with a password while DISABLE_PASSWORD_LOGIN is on
	ErrPasswordLoginOff = errors.New("signing in with a password is turned off on this server: use SSO")
	// ErrSSONoEmail is for a user whose email address the provider doesn't give
	ErrSSONoEmail = errors.New("the SSO provider gave no email address")
	// ErrSSOEmailUnverified is for a user whose address the provider doesn't say is verified: it
	// could be someone else's, and would open their account
	ErrSSOEmailUnverified = errors.New("the SSO provider does not say that the email address is verified")
	// ErrSSONoAccount is for a user without an account on an install that makes none for them
	ErrSSONoAccount = errors.New("there is no account for this email address: ask for an invite")
	// ErrSSOAccountUnverified is for an existing account whose own address was never verified, on an
	// install that can verify it: whoever made it may not own the address, and would keep their
	// password to an account that the owner now uses
	ErrSSOAccountUnverified = errors.New("an account with this email address exists, but its address was never verified")
	// ErrWrongTwoFACode is for a 2FA code after SSO that is not right
	ErrWrongTwoFACode = errors.New("invalid 2FA token")
)

// tooOftenError refuses an SSO sign-in for a while: too many 2FA codes for one account, or too many
// open signups from one address
type tooOftenError struct{ retryAfter time.Duration }

func (e *tooOftenError) Error() string { return "too many SSO sign-ins, try again later" }

// SSOResult is what an SSO sign-in leads to: a session, or for an account with 2FA on the token to
// send the code with
type SSOResult struct {
	Login      *LoginResponse
	TwoFAToken string
}

// SSOSignup is what may give an account to someone who has none
type SSOSignup struct {
	// InviteToken is the invite they came with, or empty
	InviteToken string
	// AdmitOpen says whether an open signup may go ahead, by the limit per client address
	AdmitOpen func() (allowed bool, retryAfter time.Duration)
}

func (s SSOSignup) admit() error {
	if s.AdmitOpen == nil {
		return nil
	}
	if allowed, retryAfter := s.AdmitOpen(); !allowed {
		return &tooOftenError{retryAfter}
	}
	return nil
}

// SSOWorkspaces is what SSO needs of the workspace module. workspace.Service is one.
type SSOWorkspaces interface {
	// JoinFirstAsMember adds the user to the oldest workspace, or says that there is none
	JoinFirstAsMember(ctx context.Context, userID string) (bool, error)
}

// ssoTwoFAClaims name the account the provider's user signs in to, whose 2FA code is still to come
type ssoTwoFAClaims struct {
	UserID  string `json:"userId"`
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
	// Link is set when the account is not linked to the provider's user yet: it is once the code is
	// right, so that a sign-in without the code changes nothing about the account
	Link bool `json:"link"`
	// Replaces is the ID of the account's link that this one takes the place of, or empty
	Replaces string `json:"replaces,omitempty"`
	jwt.RegisteredClaims
}

// sso is what the service needs for SSO sign-ins
type sso struct {
	identities IdentityRepository
	accounts   *AccountService
	workspaces SSOWorkspaces
	autoCreate bool
	twoFA      *ratelimit.Limiter
}

// WithSSO lets people sign in through the install's OpenID Connect provider. autoCreate makes an
// account for anyone the provider signs in. Without this option SSO sign-ins are refused.
func WithSSO(identities IdentityRepository, accounts *AccountService, workspaces SSOWorkspaces, autoCreate bool) ServiceOption {
	return func(s *ServiceImpl) {
		s.sso = &sso{
			identities: identities, accounts: accounts, workspaces: workspaces, autoCreate: autoCreate,
			twoFA: ratelimit.New(maxSSOTwoFAAttempts, ssoTwoFAWindow),
		}
	}
}

// WithoutPasswordLogin refuses sign-in and signup with a password, as DISABLE_PASSWORD_LOGIN does
func WithoutPasswordLogin(off bool) ServiceOption {
	return func(s *ServiceImpl) { s.passwordLoginOff = off }
}

func (s *ServiceImpl) SignInWithSSO(ctx context.Context, identity SSOIdentity, signup SSOSignup) (*SSOResult, error) {
	if s.sso == nil {
		return nil, ErrSSOOff
	}
	user, linked, err := s.linkedAccountOf(ctx, identity, signup)
	if errors.Is(err, ErrAdminExists) || dbtx.IsUniqueViolation(err) {
		// Another sign-in made the account or the link meanwhile: it is there now
		user, linked, err = s.linkedAccountOf(ctx, identity, signup)
	}
	if err != nil {
		return nil, err
	}
	if asksForTwoFA(user) {
		claims := ssoTwoFAClaims{
			UserID: user.ID, Issuer: identity.Issuer, Subject: identity.Subject, Link: !linked,
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(ssoTwoFALifetime))},
		}
		if claims.Link {
			if claims.Replaces, err = s.sso.identities.FindLink(ctx, user.ID, identity.Issuer); err != nil {
				return nil, err
			}
		}
		token, err := s.tokenMaker.signFor(ctx, ssoTwoFAPurpose, claims)
		if err != nil {
			return nil, err
		}
		return &SSOResult{TwoFAToken: token}, nil
	}
	login, err := s.signedIn(ctx, user)
	if err != nil {
		return nil, err
	}
	return &SSOResult{Login: login}, nil
}

func (s *ServiceImpl) FinishSSOTwoFA(ctx context.Context, token, code string) (*LoginResponse, error) {
	if s.sso == nil {
		return nil, ErrSSOOff
	}
	var claims ssoTwoFAClaims
	if err := s.tokenMaker.verifyFor(ctx, ssoTwoFAPurpose, token, &claims); err != nil {
		return nil, err
	}
	if allowed, retryAfter := s.sso.twoFA.Allow(claims.UserID); !allowed {
		return nil, &tooOftenError{retryAfter}
	}
	user, err := s.repo.FindByID(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrSSOExpired
	}
	if !user.Active {
		return nil, ErrAccountDisabled
	}
	if requireSecondFactor(user, code) != nil {
		return nil, ErrWrongTwoFACode
	}
	if err := s.settleLink(ctx, user, claims); err != nil {
		return nil, err
	}
	return s.signedIn(ctx, user)
}

// settleLink makes the link that waited for the 2FA code, or checks that the one the sign-in went
// by still stands. A link that another sign-in made meanwhile is newer and stays.
func (s *ServiceImpl) settleLink(ctx context.Context, user *Model, claims ssoTwoFAClaims) error {
	linked, err := s.sso.identities.FindUserID(ctx, claims.Issuer, claims.Subject)
	switch {
	case err != nil:
		return err
	case linked == user.ID:
		return nil
	case linked == "" && claims.Link:
		err := s.linkAccount(ctx, user, SSOIdentity{Issuer: claims.Issuer, Subject: claims.Subject}, claims.Replaces)
		if !dbtx.IsUniqueViolation(err) {
			return err
		}
	}
	return ErrSSOExpired
}

// asksForTwoFA is whether the account has 2FA on
func asksForTwoFA(user *Model) bool { return user.TwoFASecret != "" && user.TwoFAStatus }

// linkedAccountOf finds or makes the account of the provider's user, and links it to them. An
// account with 2FA on that is not linked yet comes back with linked false: its code comes first.
func (s *ServiceImpl) linkedAccountOf(ctx context.Context, identity SSOIdentity, signup SSOSignup) (user *Model, linked bool, err error) {
	user, linked, err = s.accountOf(ctx, identity, signup)
	if err != nil {
		return nil, false, err
	}
	if !user.Active {
		return nil, false, ErrAccountDisabled
	}
	if linked {
		return user, true, nil
	}
	if user.EmailVerifiedAt == nil && s.sso.accounts.Enabled() {
		return nil, false, ErrSSOAccountUnverified
	}
	if asksForTwoFA(user) {
		return user, false, nil
	}
	replaces, err := s.sso.identities.FindLink(ctx, user.ID, identity.Issuer)
	if err != nil {
		return nil, false, err
	}
	return user, true, s.linkAccount(ctx, user, identity, replaces)
}

// accountOf finds the account of the provider's user: the one linked to them, else the one with
// their address, which is not linked yet, else a new one if the install makes one for them
func (s *ServiceImpl) accountOf(ctx context.Context, identity SSOIdentity, signup SSOSignup) (user *Model, linked bool, err error) {
	userID, err := s.sso.identities.FindUserID(ctx, identity.Issuer, identity.Subject)
	if err != nil {
		return nil, false, err
	}
	if userID != "" {
		user, err := s.repo.FindByID(ctx, userID)
		if err == nil && user == nil {
			err = ErrUserNotFound
		}
		return user, true, err
	}
	// From here the address decides, so the provider has to vouch for it
	if validation.Validate.Var(identity.Email, "required,email") != nil {
		return nil, false, ErrSSONoEmail
	}
	if !identity.EmailVerified {
		return nil, false, ErrSSOEmailUnverified
	}
	existing, err := s.repo.FindByEmailIgnoringCase(ctx, identity.Email)
	if err != nil || existing != nil {
		return existing, false, err
	}
	created, err := s.createForSSO(ctx, identity, signup)
	return created, true, err
}

// linkAccount links an account to the provider's user who owns its address, which is verified by it.
// The link takes the place of the one named by replaces, if any.
func (s *ServiceImpl) linkAccount(ctx context.Context, user *Model, identity SSOIdentity, replaces string) error {
	var lifted []workspace.ID
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		err := s.sso.identities.Link(ctx, user.ID, identity.Issuer, identity.Subject, replaces)
		if err != nil || user.EmailVerifiedAt != nil {
			return err
		}
		lifted, err = s.sso.accounts.confirmEmail(ctx, user.ID, time.Now().UTC())
		return err
	})
	if err != nil {
		return err
	}
	s.sso.accounts.wake(ctx, lifted)
	if replaces != "" {
		// As a password reset by email would, the verified address gives the account to whoever
		// holds it now. It happens when the provider's user was made anew.
		s.logger.Warnw("An account was linked to another user of the SSO provider with the same verified email address", "userId", user.ID)
	} else {
		s.logger.Infow("An account was linked to a user of the SSO provider", "userId", user.ID)
	}
	return nil
}

// ssoPlacement is how an account that SSO makes is stored, and what gives it its place in a workspace
type ssoPlacement struct {
	create func(ctx context.Context, user *Model) (*Model, error)
	place  func(ctx context.Context, userID string) error
}

// ssoPlacementFor says who gets an account, by the rules of signup: whom an invite names, the
// install's first user, anyone in open mode, and anyone the provider signs in when the install
// says so. Everyone else gets ErrSSONoAccount.
func (s *ServiceImpl) ssoPlacementFor(ctx context.Context, email string, signup SSOSignup) (*ssoPlacement, error) {
	if inviteToken := signup.InviteToken; inviteToken != "" {
		if err := s.invites.CheckInvite(ctx, inviteToken, email); err != nil {
			return nil, err
		}
		return &ssoPlacement{create: s.repo.Create, place: func(ctx context.Context, userID string) error {
			_, err := s.invites.AcceptInvite(ctx, inviteToken, userID)
			return err
		}}, nil
	}
	exists, err := s.repo.AnyUser(ctx)
	switch {
	case err != nil:
		return nil, err
	case !exists:
		return &ssoPlacement{create: s.repo.CreateFirst, place: func(ctx context.Context, userID string) error {
			return s.joinFirstWorkspace(ctx, userID, false)
		}}, nil
	case s.openSignup != nil && s.openSignup(ctx):
		if err := signup.admit(); err != nil {
			return nil, err
		}
		return &ssoPlacement{create: s.repo.Create, place: s.ownNewWorkspace}, nil
	case s.sso.autoCreate:
		return &ssoPlacement{create: s.repo.Create, place: s.joinFirstAsMember}, nil
	}
	return nil, ErrSSONoAccount
}

// joinFirstAsMember adds the user to the install's oldest workspace. Without one there is no place for
// them, and so no account.
func (s *ServiceImpl) joinFirstAsMember(ctx context.Context, userID string) error {
	joined, err := s.sso.workspaces.JoinFirstAsMember(ctx, userID)
	if err == nil && !joined {
		return ErrSSONoAccount
	}
	return err
}

// ownNewWorkspace gives the user a workspace of their own
func (s *ServiceImpl) ownNewWorkspace(ctx context.Context, userID string) error {
	made, err := s.workspaces.Create(ctx, workspace.FirstWorkspaceName)
	if err != nil {
		return err
	}
	return s.workspaces.AddMember(ctx, made.ID, userID, workspace.RoleOwner)
}

// createForSSO makes an account without a password for the provider's user, with their place in a
// workspace, in one transaction
func (s *ServiceImpl) createForSSO(ctx context.Context, identity SSOIdentity, signup SSOSignup) (*Model, error) {
	// Decided before the transaction: SQLite's one connection is held by it
	placement, err := s.ssoPlacementFor(ctx, identity.Email, signup)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	// No password: nothing hashes to an empty string, so no password signs in to the account
	user := &Model{Email: identity.Email, Active: true, CreatedAt: now, UpdatedAt: now}
	var lifted []workspace.ID
	err = s.transactor.WithTx(ctx, func(ctx context.Context) error {
		created, err := placement.create(ctx, user)
		if err != nil {
			return err
		}
		user = created
		if err := placement.place(ctx, user.ID); err != nil {
			return err
		}
		// The provider verified the address. This comes after the place, so that the workspaces it
		// lets run are woken below, once they are committed, and not by the place.
		lifted, err = s.sso.accounts.confirmEmail(ctx, user.ID, now)
		if err != nil {
			return err
		}
		user.EmailVerifiedAt = &now
		return s.sso.identities.Link(ctx, user.ID, identity.Issuer, identity.Subject, "")
	})
	if err != nil {
		return nil, err
	}
	s.sso.accounts.wake(ctx, lifted)
	s.logger.Infow("An account was made for a user of the SSO provider", "userId", user.ID)
	return user, nil
}

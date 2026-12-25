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
	// ErrTooManyTwoFACodes is for an account that was tried with too many 2FA codes
	ErrTooManyTwoFACodes = errors.New("too many 2FA codes, try again later")
)

// SSOResult is what an SSO sign-in leads to: a session, or for an account with 2FA on the token to
// send the code with
type SSOResult struct {
	Login      *LoginResponse
	TwoFAToken string
}

// SSOWorkspaces is what SSO needs of the workspace module. workspace.Service is one.
type SSOWorkspaces interface {
	JoinFirstAsMember(ctx context.Context, userID string) error
}

// ssoTwoFAClaims name the user the provider signed in, whose 2FA code is still to come
type ssoTwoFAClaims struct {
	UserID string `json:"userId"`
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

func (s *ServiceImpl) SignInWithSSO(ctx context.Context, identity SSOIdentity, inviteToken string) (*SSOResult, error) {
	if s.sso == nil {
		return nil, ErrSSOOff
	}
	user, err := s.accountOf(ctx, identity, inviteToken)
	if errors.Is(err, ErrAdminExists) || dbtx.IsUniqueViolation(err) {
		// Another sign-in made the account or the link meanwhile: it is there now
		user, err = s.accountOf(ctx, identity, inviteToken)
	}
	if err != nil {
		return nil, err
	}
	if !user.Active {
		return nil, ErrAccountDisabled
	}
	if user.TwoFASecret != "" && user.TwoFAStatus {
		token, err := s.tokenMaker.signFor(ctx, ssoTwoFAPurpose, ssoTwoFAClaims{
			UserID:           user.ID,
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(ssoTwoFALifetime))},
		})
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
	if allowed, _ := s.sso.twoFA.Allow(claims.UserID); !allowed {
		return nil, ErrTooManyTwoFACodes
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
	return s.signedIn(ctx, user)
}

// accountOf finds the account of the provider's user: the one linked to them, else the one with
// their address, which is linked from then on, else a new one if the install makes one for them
func (s *ServiceImpl) accountOf(ctx context.Context, identity SSOIdentity, inviteToken string) (*Model, error) {
	linked, err := s.sso.identities.FindUserID(ctx, identity.Issuer, identity.Subject)
	if err != nil {
		return nil, err
	}
	if linked != "" {
		user, err := s.repo.FindByID(ctx, linked)
		if err == nil && user == nil {
			err = ErrUserNotFound
		}
		return user, err
	}
	// From here the address decides, so the provider has to vouch for it
	if validation.Validate.Var(identity.Email, "required,email") != nil {
		return nil, ErrSSONoEmail
	}
	if !identity.EmailVerified {
		return nil, ErrSSOEmailUnverified
	}
	existing, err := s.repo.FindByEmailIgnoringCase(ctx, identity.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, s.linkExisting(ctx, existing, identity)
	}
	return s.createForSSO(ctx, identity, inviteToken)
}

// linkExisting links an account to the provider's user who owns its address
func (s *ServiceImpl) linkExisting(ctx context.Context, user *Model, identity SSOIdentity) error {
	if !user.Active {
		return ErrAccountDisabled
	}
	if user.EmailVerifiedAt == nil && s.sso.accounts.Enabled() {
		return ErrSSOAccountUnverified
	}
	replaced := false
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		replaced, err = s.sso.identities.Link(ctx, user.ID, identity.Issuer, identity.Subject)
		return err
	})
	if err != nil {
		return err
	}
	if replaced {
		// As a password reset by email would, the verified address gives the account to whoever
		// holds it now. It happens when the provider's user was made anew.
		s.logger.Warnw("An account was linked to another user of the SSO provider with the same verified email address", "userId", user.ID)
	} else {
		s.logger.Infow("An account was linked to a user of the SSO provider", "userId", user.ID)
	}
	if user.EmailVerifiedAt == nil {
		return s.sso.accounts.ConfirmEmail(ctx, user.ID)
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
func (s *ServiceImpl) ssoPlacementFor(ctx context.Context, email, inviteToken string) (*ssoPlacement, error) {
	if inviteToken != "" {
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
		return &ssoPlacement{create: s.repo.Create, place: s.ownNewWorkspace}, nil
	case s.sso.autoCreate:
		return &ssoPlacement{create: s.repo.Create, place: s.sso.workspaces.JoinFirstAsMember}, nil
	}
	return nil, ErrSSONoAccount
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
func (s *ServiceImpl) createForSSO(ctx context.Context, identity SSOIdentity, inviteToken string) (*Model, error) {
	// Decided before the transaction: SQLite's one connection is held by it
	placement, err := s.ssoPlacementFor(ctx, identity.Email, inviteToken)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	// No password: nothing hashes to an empty string, so no password signs in to the account
	user := &Model{Email: identity.Email, Active: true, CreatedAt: now, UpdatedAt: now}
	err = s.transactor.WithTx(ctx, func(ctx context.Context) error {
		created, err := placement.create(ctx, user)
		if err != nil {
			return err
		}
		user = created
		// The provider verified the address. This comes before the place, so that a role that
		// needs a verified owner finds one.
		if err := s.sso.accounts.accounts.MarkEmailVerified(ctx, user.ID, now); err != nil {
			return err
		}
		user.EmailVerifiedAt = &now
		if err := placement.place(ctx, user.ID); err != nil {
			return err
		}
		_, err = s.sso.identities.Link(ctx, user.ID, identity.Issuer, identity.Subject)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.logger.Infow("An account was made for a user of the SSO provider", "userId", user.ID)
	return user, nil
}

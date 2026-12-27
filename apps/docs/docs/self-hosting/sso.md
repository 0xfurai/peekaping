---
sidebar_position: 3
---

# Single sign-on (SSO)

Peekaping can let people sign in through an OpenID Connect provider, such as Authentik, Authelia, Keycloak, Google or Microsoft Entra ID. The sign-in page then shows a "Continue with ..." button beside the password form, or alone when you turn passwords off. An install has one provider, and you set it in the environment.

## Set it up

1. At your provider, create a confidential web client (one with a client secret) that uses the authorization code flow. Its redirect URI is your `CLIENT_URL` followed by `/sso/callback`:

   ```text
   https://peekaping.example.com/sso/callback
   ```

2. Give Peekaping the client:

   ```bash
   CLIENT_URL=https://peekaping.example.com
   OIDC_ISSUER_URL=https://auth.example.com/application/o/peekaping/
   OIDC_CLIENT_ID=peekaping
   OIDC_CLIENT_SECRET=the-secret-of-the-client
   OIDC_PROVIDER_NAME=Authentik
   ```

3. Restart Peekaping and open the sign-in page.

The Peekaping server, and not only the browser, must be able to reach the issuer URL. Use an `https://` issuer: with an `http://` one the client secret and the tokens travel unencrypted, so it is only for a network you trust, and the server's log warns about it. The endpoints of an `https://` issuer must be `https://` too.

| Variable | Default | Description |
|----------|---------|-------------|
| `OIDC_ISSUER_URL` | empty | The issuer, exactly as the provider states it, with or without the slash at the end. Peekaping reads `<issuer>/.well-known/openid-configuration` |
| `OIDC_CLIENT_ID` | empty | The client's ID |
| `OIDC_CLIENT_SECRET` | empty | The client's secret. Set these three together: one or two of them stop startup |
| `OIDC_PROVIDER_NAME` | `SSO` | The provider's name on the button |
| `OIDC_SCOPES` | `openid email profile` | The scopes to ask for, separated by spaces |
| `OIDC_AUTO_CREATE_USERS` | `false` | Make an account for anyone the provider signs in. See [Who gets in](#who-gets-in) |
| `OIDC_TRUST_EMAIL` | `false` | Take the provider's email addresses as verified when it doesn't say so. See [Verified email addresses](#verified-email-addresses) |
| `DISABLE_PASSWORD_LOGIN` | `false` | Refuse passwords. See [Turn passwords off](#turn-passwords-off) |

## Who gets in

Someone who signs in through the provider for the first time gets the account with the same email address, and it is linked to them. After that the link decides, so a new email address at the provider doesn't lock them out. Their password keeps working too.

Without such an account:

- **By default they are refused.** Send them an [invite](../architecture/api-server.md#signup-configuration): they open its link, continue with the provider, and join that workspace with the invite's role. The email address at the provider must be the invited one.
- **With `OIDC_AUTO_CREATE_USERS=true`** they get an account and join the install's oldest workspace as a member. Use it when the provider itself decides who may use Peekaping, and limit there who may use the client. With Google, that means an internal app of your organization: otherwise anyone with a Google account can get in.
- **On an install without users** the first person to sign in becomes its owner and instance admin, as with a password signup.
- **With `SIGNUP_MODE=open`** they get an account and a workspace of their own. This counts toward the limit of 5 signups an hour per client address.

An account that SSO made has no password. An account with two-factor authentication in Peekaping is still asked for its code after SSO.

Peekaping doesn't read groups or roles from the provider. Removing someone at the provider stops their next SSO sign-in, but doesn't end a session they have or stop a password they set: disable the account in Admin → Users for that.

## Verified email addresses

An email address opens the account it belongs to, so Peekaping takes it only when the provider says it is verified (the `email_verified` claim, in the ID token or from the userinfo endpoint). Otherwise the sign-in stops with "Your sign-in provider didn't confirm your email address".

`OIDC_TRUST_EMAIL=true` skips that check.

:::warning
Set it only when an administrator manages the email addresses at your provider. If people can change their own address there without proving that it is theirs, anyone can enter another person's address and get their Peekaping account.
:::

When Peekaping has a [sender for account emails](../architecture/api-server.md#account-emails-configuration), an existing account must have verified its own address too before SSO opens it. Reset its password through "Forgot password?" to do that.

## Turn passwords off

`DISABLE_PASSWORD_LOGIN=true` leaves SSO as the only way in: the password form is gone, and the API refuses sign-in and signup with a password. It needs the provider to be set up, or startup stops. API keys and sessions that are already open keep working.

Before you turn passwords off, keep a way back in for when the provider is down or set up wrong:

1. Make sure an instance admin has a password, and sign in with it once. An account that SSO made has none, and that includes the first user of an install that started with SSO. They set one through "Forgot password?" if Peekaping has a sender for account emails, or with a reset link that an instance admin makes in Admin → Users, for their own account too.
2. Sign in through SSO once as an instance admin.

If nobody can sign in later, remove `DISABLE_PASSWORD_LOGIN`, restart, and sign in with that password.

## Notes for providers

These were written from the providers' documentation. Keycloak is the one Peekaping's sign-in was tested against.

### Keycloak

The issuer is `https://<host>/realms/<realm>`. Turn on "Client authentication" for the client. The user's "Email verified" switch must be on.

### Authentik

The issuer is on the provider's page, `https://<host>/application/o/<application>/` with the slash at the end. Since 2025.10 Authentik says that no address is verified. Either set `OIDC_TRUST_EMAIL=true`, if your users can't change their own address, or use a scope mapping of your own, as in [Authentik's guide](https://docs.goauthentik.io/add-secure-apps/providers/oauth2/verify-email-address/).

### Authelia

The issuer is Authelia's root address, such as `https://auth.example.com`. Register the client with `token_endpoint_auth_method: 'client_secret_basic'`, the scopes `openid`, `email` and `profile`, and `public: false`. Authelia gives the email address from its userinfo endpoint, which Peekaping reads, so it needs no claims policy.

### Google

The issuer is `https://accounts.google.com`.

### Microsoft Entra ID

The issuer is `https://login.microsoftonline.com/<tenant ID>/v2.0`. Use your tenant's ID, not `common`. Entra doesn't send `email_verified`, so it needs `OIDC_TRUST_EMAIL=true`. [Microsoft warns](https://learn.microsoft.com/en-us/entra/identity-platform/optional-claims-reference) that the `email` claim can change and isn't guaranteed to be correct. Use it only with a single tenant whose administrators you trust with every Peekaping account.

## Troubleshooting

The server's log says why a sign-in failed, on lines with `[sso]`.

- **"The sign-in provider can't be reached"**: the server can't read the discovery document, or the issuer in it differs from `OIDC_ISSUER_URL`. Compare them character by character, with the slash at the end.
- **The provider refuses the redirect URI**: it must be `CLIENT_URL` (or the public URL in Admin → Settings) followed by `/sso/callback`, with the same scheme and port.
- **"The sign-in didn't complete"**: it took over 10 minutes, was finished in another tab, or the provider refused the client's secret.
- **A provider with a certificate of your own CA**: mount the CA's certificate and set `SSL_CERT_FILE` to its path. That replaces the system's list, so the file must also hold the public CAs your monitors need.

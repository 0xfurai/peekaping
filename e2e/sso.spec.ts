import { test, expect, request, type APIRequestContext, type Browser, type Page } from '@playwright/test';
import { apiBaseURL } from './support/admin';
import { adminAPI, randomID } from './support/api';
import { createKeycloakUser, keycloakHostRule, keycloakPassword, keycloakURL } from './support/keycloak';
import { adminWorkspace, removeFromWorkspace } from './support/members';
import { totp } from './support/totp';

// People sign in through a real OpenID Connect provider, Keycloak (PP-38). It needs an install
// whose OIDC_* settings name the one of docker-compose.e2e.yml, and skips without E2E_KEYCLOAK_URL.
test.skip(!keycloakURL, 'needs an install with Keycloak as its SSO provider, and E2E_KEYCLOAK_URL');
test.use({ launchOptions: { args: [keycloakHostRule] } });

const password = 'SsoMemberPassword1234!';

// A browser of someone signed out of both Peekaping and Keycloak
async function visitorPage(browser: Browser): Promise<Page> {
  const context = await browser.newContext({
    baseURL: test.info().project.use.baseURL,
    storageState: { cookies: [], origins: [] },
  });
  return context.newPage();
}

// Leaves the page the visitor is on for Keycloak, and signs in there
async function continueWithKeycloak(page: Page, username: string) {
  await page.getByRole('button', { name: 'Continue with Keycloak' }).click();
  await page.locator('#username').fill(username);
  await page.locator('#password').fill(keycloakPassword);
  await page.locator('#kc-login').click();
}

async function inviteToken(api: APIRequestContext, email: string): Promise<string> {
  const response = await api.post('workspace/invites', { data: { email, role: 'member' } });
  expect(response.ok(), `invite ${email}: ${await response.text()}`).toBeTruthy();
  const token = JSON.stringify(await response.json()).match(/\/invite\/([\w.~-]+)/)?.[1];
  expect(token, 'the invite link of the answer').toBeTruthy();
  return token!;
}

test('@critical someone without an account joins with an invite through SSO, and signs in with it again', async ({
  page,
  browser,
}) => {
  const username = `sso-invited-${randomID()}`;
  const email = `${username}@example.com`;
  await createKeycloakUser(username, email);
  const api = await adminAPI(page);
  const visitor = await visitorPage(browser);
  try {
    const workspace = await adminWorkspace(api);
    await visitor.goto(`/invite/${await inviteToken(api, email)}`);
    await continueWithKeycloak(visitor, username);
    await expect(visitor).toHaveURL(new RegExp(`/w/${workspace.id}/monitors$`));

    // They have no password, so nothing asks for one
    await visitor.goto(`/w/${workspace.id}/security`);
    await expect(visitor.getByText('You sign in through SSO, so your account has no password.')).toBeVisible();
    await expect(visitor.locator('input[type="password"]')).toHaveCount(0);

    // The next sign-in needs no invite
    const again = await visitorPage(browser);
    await again.goto('/login');
    await continueWithKeycloak(again, username);
    await expect(again).toHaveURL(new RegExp(`/w/${workspace.id}/monitors$`));
    await again.context().close();
  } finally {
    await visitor.context().close();
    await removeFromWorkspace(api, email);
    await api.dispose();
  }
});

test('@critical SSO opens the account with the same email, and still asks for its 2FA code', async ({ page, browser }) => {
  const username = `sso-linked-${randomID()}`;
  const email = `${username}@example.com`;
  await createKeycloakUser(username, email);
  const api = await adminAPI(page);
  const visitor = await visitorPage(browser);
  try {
    // An account with a password and 2FA, made as someone without SSO would
    const workspace = await adminWorkspace(api);
    const token = await inviteToken(api, email);
    await visitor.goto('/login');
    const anonymous = await request.newContext({ baseURL: `${await apiBaseURL(visitor)}/` });
    const registered = await anonymous.post('auth/register', { data: { email, password, inviteToken: token } });
    expect(registered.ok(), `register: ${await registered.text()}`).toBeTruthy();
    const { accessToken } = (await registered.json()).data;
    const headers = { Authorization: `Bearer ${accessToken}` };
    const setup = await anonymous.post('auth/2fa/setup', { headers, data: { email, password } });
    expect(setup.ok(), `2FA setup: ${await setup.text()}`).toBeTruthy();
    const { secret } = await setup.json();
    // The code of the step before, so that the sign-in below can use the current one: a code works once
    const verified = await anonymous.post('auth/2fa/verify', {
      headers,
      data: { email, code: totp(secret, Date.now() - 30_000) },
    });
    expect(verified.ok(), `2FA verify: ${await verified.text()}`).toBeTruthy();
    await anonymous.dispose();

    await continueWithKeycloak(visitor, username);
    await expect(visitor.getByText('Two-Factor Authentication Required')).toBeVisible();
    const code = visitor.locator('input[name="code"]');
    // A code from five minutes ahead is outside the window the server accepts.
    await code.fill(totp(secret, Date.now() + 5 * 60_000));
    await visitor.getByRole('button', { name: 'Verify 2FA' }).click();
    await expect(visitor.getByText('The code is wrong. Try again.')).toBeVisible();
    await code.fill(totp(secret));
    await visitor.getByRole('button', { name: 'Verify 2FA' }).click();
    await expect(visitor).toHaveURL(new RegExp(`/w/${workspace.id}/monitors$`));
  } finally {
    await visitor.context().close();
    await removeFromWorkspace(api, email);
    await api.dispose();
  }
});

for (const { who, emailVerified, message } of [
  {
    who: 'someone without an account or an invite',
    emailVerified: true,
    message: 'There is no account for your email address. Ask an admin for an invite.',
  },
  {
    who: 'someone whose email address Keycloak did not verify',
    emailVerified: false,
    message: "Your sign-in provider didn't confirm your email address. Ask an admin for help.",
  },
]) {
  test(`@critical SSO refuses ${who}`, async ({ browser }) => {
    const username = `sso-refused-${randomID()}`;
    await createKeycloakUser(username, `${username}@example.com`, { emailVerified });
    const visitor = await visitorPage(browser);
    await visitor.goto('/login');
    await continueWithKeycloak(visitor, username);
    await expect(visitor.getByText(message)).toBeVisible();
    await visitor.getByRole('link', { name: 'Back to sign in' }).click();
    await expect(visitor.getByRole('button', { name: 'Continue with Keycloak' })).toBeVisible();
    await visitor.context().close();
  });
}

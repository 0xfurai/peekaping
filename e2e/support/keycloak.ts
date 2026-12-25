import { expect, request } from '@playwright/test';

// The SSO provider of an e2e stack (Keycloak in docker-compose.e2e.yml, with the `sso` profile), as
// the tests reach it. Unset where the install has none, which is how the SSO spec tells.
export const keycloakURL = process.env.E2E_KEYCLOAK_URL;

// The stack's own name for Keycloak, which is in the address the install sends the browser to,
// points at the published port
export const keycloakHostRule = '--host-resolver-rules=MAP keycloak 127.0.0.1';

export const keycloakPassword = 'keycloak-password';

// Adds a user to the realm that e2e/keycloak/realm.json makes. The realm lives as long as the
// container, so nothing removes them.
export async function createKeycloakUser(username: string, email: string, { emailVerified = true } = {}) {
  if (!keycloakURL) throw new Error('E2E_KEYCLOAK_URL is not set');
  const api = await request.newContext({ baseURL: `${keycloakURL.replace(/\/$/, '')}/` });
  try {
    const login = await api.post('realms/master/protocol/openid-connect/token', {
      form: { grant_type: 'password', client_id: 'admin-cli', username: 'admin', password: 'admin' },
    });
    expect(login.ok(), `sign in to Keycloak: ${await login.text()}`).toBeTruthy();
    const { access_token: token } = await login.json();
    const created = await api.post('admin/realms/e2e/users', {
      headers: { Authorization: `Bearer ${token}` },
      data: {
        username,
        email,
        emailVerified,
        enabled: true,
        // Without a name Keycloak asks for one at the first sign-in
        firstName: 'E2E',
        lastName: username,
        credentials: [{ type: 'password', value: keycloakPassword, temporary: false }],
      },
    });
    expect(created.status(), `create the Keycloak user: ${await created.text()}`).toBe(201);
  } finally {
    await api.dispose();
  }
}

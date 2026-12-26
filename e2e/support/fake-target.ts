import { expect, type APIRequestContext } from '@playwright/test';

// The e2e target (e2e/fake-target/server.mjs), run by docker-compose.e2e.yml.
// Monitors reach it by its compose service name; the tests control it
// through its published port.
export const targetHost = process.env.E2E_TARGET_HOST ?? 'e2e-target';
export const targetPort = 3033;
const targetControlURL = process.env.E2E_TARGET_URL ?? 'http://localhost:3033';

// A URL a monitor can check: it answers 200 until a test sets another status.
export const targetURL = (id: string) => `http://${targetHost}:${targetPort}/targets/${id}`;

// The same target for a WebSocket monitor: it accepts the upgrade until a test sets a status other than 200.
export const targetWebSocketURL = (id: string) => `ws://${targetHost}:${targetPort}/targets/${id}`;

// A URL a webhook notification channel can post to; receivedWebhooks reads it back.
export const webhookURL = (id: string) => `http://${targetHost}:${targetPort}/webhooks/${id}`;

// The address of a stand-in for an Apprise API server; receivedWebhooks reads back what it got.
export const appriseURL = (id: string) => `http://${targetHost}:${targetPort}/apprise/${id}`;

export async function setTargetStatus(
  request: APIRequestContext,
  id: string,
  status: number,
  { rejectContentType = false }: { rejectContentType?: boolean } = {},
) {
  const response = await request.put(`${targetControlURL}/targets/${id}`, {
    data: { status, rejectContentType },
  });
  expect(response.ok(), `set e2e target ${id} to ${status}`).toBeTruthy();
}

export type ReceivedWebhook = {
  receivedAt: string;
  path: string;
  headers: Record<string, string>;
  // Webhook channels with the JSON body send {heartbeat, monitor, msg}.
  // heartbeat.time is an RFC 3339 timestamp with up to nanosecond precision.
  body: { heartbeat: { status: number; msg: string; time: string }; monitor: { name: string }; msg: string };
  // The body as it was sent, for checking a signature over it.
  rawBody: string;
};

export async function receivedWebhooks(request: APIRequestContext, id: string): Promise<ReceivedWebhook[]> {
  const response = await request.get(`${targetControlURL}/webhooks/${id}`);
  expect(response.ok(), `read webhooks ${id} from the e2e target`).toBeTruthy();
  return response.json();
}

// Sets when a domain under .test expires, as its registry answers the server (RDAP_BOOTSTRAP_URL)
export async function setDomainExpiry(request: APIRequestContext, domain: string, expiresAt: Date) {
  const response = await request.put(`${targetControlURL}/domains/${domain}`, {
    data: { expiresAt: expiresAt.toISOString() },
  });
  expect(response.ok(), `set when ${domain} expires`).toBeTruthy();
}

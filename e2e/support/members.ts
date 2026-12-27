import { expect, type APIRequestContext } from '@playwright/test';
import { deleteCreated } from './api';

const UUID = '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}';

export async function adminWorkspace(api: APIRequestContext): Promise<{ id: string; name: string }> {
  const me = await api.get('me');
  expect(me.ok(), await me.text()).toBeTruthy();
  const { defaultWorkspaceId, workspaces } = (await me.json()).data as {
    defaultWorkspaceId: string;
    workspaces: { id: string; name: string }[];
  };
  expect(defaultWorkspaceId).toMatch(new RegExp(`^${UUID}$`));
  const workspace = workspaces.find((w) => w.id === defaultWorkspaceId);
  expect(workspace, 'the e2e admin is in their default workspace').toBeTruthy();
  return workspace!;
}

// Runs every step even when an earlier one throws, then reports all the failures at once, so a
// failed cleanup step can't leave the ones after it undone.
export async function runAll(steps: (() => Promise<void>)[]) {
  const failures: unknown[] = [];
  for (const step of steps) {
    try {
      await step();
    } catch (error) {
      failures.push(error);
    }
  }
  if (failures.length === 1) throw failures[0];
  if (failures.length > 1) throw new AggregateError(failures, `${failures.length} cleanup steps failed`);
}

// Removes what the test left in the admin's workspace if it failed before the UI did: the member
// (who stays a user, with a workspace of their own, since there is no API to delete a user) and
// the invite. Every deletion is tried, whichever of the others fails, and a listing that fails
// fails the test rather than skip its deletions unseen.
export async function removeFromWorkspace(api: APIRequestContext, email: string) {
  await runAll([
    async () => {
      const invites = await api.get('workspace/invites');
      expect(invites.ok(), `listing the invites to clean up: ${await invites.text()}`).toBeTruthy();
      const mine = ((await invites.json()).data as { id: string; email: string }[]).filter((i) => i.email === email);
      await runAll(mine.map((invite) => () => deleteCreated(api, `workspace/invites/${invite.id}`)));
    },
    async () => {
      const members = await api.get('workspace/members');
      expect(members.ok(), `listing the members to clean up: ${await members.text()}`).toBeTruthy();
      const mine = ((await members.json()).data as { userId: string; email: string }[]).filter((m) => m.email === email);
      await runAll(mine.map((member) => () => deleteCreated(api, `workspace/members/${member.userId}`)));
    },
  ]);
}

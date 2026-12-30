import { z } from "zod";

// Save only the monitor filters, never the whole location or unrelated query parameters.
const view = z.object({
  name: z.string().trim().min(1),
  search: z.string(),
  active: z.enum(["all", "active", "inactive"]),
  status: z.enum(["all", "up", "down", "maintenance"]),
  type: z.string(),
  tags: z.array(z.string()),
});

export type MonitorView = z.infer<typeof view>;

const key = (userId: string, workspaceId: string) =>
  `peekaping:monitor-views:${userId}:${workspaceId}`;

export function readViews(userId: string, workspaceId: string): MonitorView[] {
  try {
    const stored = localStorage.getItem(key(userId, workspaceId));
    return stored ? view.array().parse(JSON.parse(stored)) : [];
  } catch {
    return [];
  }
}

export function writeViews(userId: string, workspaceId: string, views: MonitorView[]): boolean {
  try {
    localStorage.setItem(key(userId, workspaceId), JSON.stringify(views));
    return true;
  } catch {
    return false;
  }
}

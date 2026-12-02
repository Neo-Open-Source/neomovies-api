import type { Hono } from 'hono';
import type { Store } from '../../../core/ports';
import { ok, storeFail } from '../respond';
import { ScheduleQuery } from '../schemas';

const DAY_MS = 86_400_000;

// The client groups episodes by its own local day, so the window starts one day
// early and ends one day late to cover every timezone offset.
function window(days: number): { from: number; to: number } {
  const startOfToday = new Date().setUTCHours(0, 0, 0, 0);
  const from = startOfToday - DAY_MS;
  return { from, to: from + (days + 1) * DAY_MS };
}

export function scheduleRoutes(app: Hono, store: Store): void {
  app.get('/api/v1/catalog/schedule', async (c) => {
    const query = ScheduleQuery.safeParse(c.req.query());
    if (!query.success) {
      return c.json({ success: false, error: 'invalid schedule query' }, 400);
    }

    const { from, to } = window(query.data.days);
    const result = await store.readSchedule(from, to, query.data.site);
    if (!result.ok) return storeFail(c, result.error);

    return ok(c, { items: result.value });
  });
}

import type { Site } from '../../../core/domain';
import { attempt, type Result } from '../../../core/result';
import type { Sql } from '../client';
import { computeFacets } from '../read/facets';

const FACET_SITES: readonly (Site | 'all')[] = ['all', 'neoani', 'neowatch'];

export function refreshFacets(sql: Sql, now: number): Promise<Result<void>> {
  return attempt(async () => {
    for (const site of FACET_SITES) {
      const facets = await computeFacets(sql, site);
      await sql.execute({
        sql: 'INSERT INTO facet (site, payload, computed_at) VALUES (?,?,?) ON CONFLICT(site) DO UPDATE SET payload=excluded.payload, computed_at=excluded.computed_at',
        args: [site, JSON.stringify(facets), now],
      });
    }
  });
}

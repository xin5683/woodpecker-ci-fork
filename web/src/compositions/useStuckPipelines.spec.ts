import { describe, expect, it, vi } from 'vitest';

import type { StuckPipeline } from '~/lib/api/types';

const getUserStuckPipelines = vi.fn();

vi.mock('~/compositions/useApiClient', () => ({
  default: () => ({ getUserStuckPipelines }),
}));

const { useStuckPipelines } = await import('./useStuckPipelines');

describe('useStuckPipelines', () => {
  it('loads the stuck pipelines and recognizes them by repo and number', async () => {
    const pipeline: StuckPipeline = {
      repo_id: 3,
      repo_full_name: 'org/repo',
      pipeline_number: 42,
      created: 1,
      workflows: [{ name: 'build', reason: 'waited_too_long' }],
    };
    getUserStuckPipelines.mockResolvedValue([pipeline]);

    const s = useStuckPipelines();
    await s.load();

    expect(getUserStuckPipelines).toHaveBeenCalledWith({ silent: true });
    expect(s.stuck.value).toEqual([pipeline]);
    expect(s.isStuck(3, 42)).toBe(true);
    expect(s.isStuck(3, 43)).toBe(false);
    expect(s.isStuck(4, 42)).toBe(false);
  });

  it('hides dismissed pipelines and forgets them once they are no longer stuck', async () => {
    const a: StuckPipeline = { repo_id: 1, repo_full_name: 'o/a', pipeline_number: 1, created: 1, workflows: [] };
    const b: StuckPipeline = { repo_id: 1, repo_full_name: 'o/a', pipeline_number: 2, created: 1, workflows: [] };
    getUserStuckPipelines.mockResolvedValue([a, b]);

    const s = useStuckPipelines();
    await s.load();
    s.dismiss(a);

    expect(s.visible.value).toEqual([b]);
    expect(s.isStuck(1, 1)).toBe(true);
    expect(JSON.parse(localStorage.getItem('crow-stuck-pipelines-dismissed') ?? '[]')).toEqual(['1-1']);

    getUserStuckPipelines.mockResolvedValue([b]);
    await s.load();
    expect(JSON.parse(localStorage.getItem('crow-stuck-pipelines-dismissed') ?? '[]')).toEqual([]);

    s.dismissAll();
    expect(s.visible.value).toEqual([]);
  });
});

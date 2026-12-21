import { describe, expect, it, vi } from 'vitest';

import type { Artifact, RepoArtifacts } from './types';

import CrowClient from '.';

function artifacts(count: number, offset = 0): Artifact[] {
  return Array.from({ length: count }, (_, i) => ({ id: offset + i + 1, name: 'part' }) as Artifact);
}

describe('getPipelineArtifacts', () => {
  it('requests further pages until one comes back short', async () => {
    const client = new CrowClient('', null, 'csrf');
    const pages: RepoArtifacts[] = [
      { enabled: true, entries: artifacts(50) },
      { enabled: true, entries: artifacts(1, 50) },
    ];
    const get = vi.spyOn(client, '_get').mockImplementation(async () => Promise.resolve(pages.shift()));

    const result = await client.getPipelineArtifacts(3, 8);

    expect(get.mock.calls.map(([path]) => path)).toEqual([
      '/api/v1/repos/3/artifacts?pipeline_id=8&page=1&perPage=50',
      '/api/v1/repos/3/artifacts?pipeline_id=8&page=2&perPage=50',
    ]);
    expect(result.enabled).toBe(true);
    expect(result.entries).toHaveLength(51);
  });
});

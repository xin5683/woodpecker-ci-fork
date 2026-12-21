import type { PipelineLog } from '~/lib/api/types';
import { encode } from 'js-base64';
import { describe, expect, it } from 'vitest';

import { findFilesInLog } from './changed-files-in-log';

function logs(...lines: string[]): PipelineLog[] {
  return lines.map((text, line) => ({ id: line, step_id: 1, time: 0, line, data: encode(text), type: 0 }));
}

describe('findFilesInLog', () => {
  it('reports the first line mentioning a whole path', () => {
    const found = findFilesInLog(
      ['internal/router/chain.go'],
      logs('compiling', 'error in internal/router/chain.go', 'internal/router/chain.go again'),
    );
    expect(found).toEqual(new Map([['internal/router/chain.go', 2]]));
  });

  it('recognises a file name with a line number, as a test runner prints it', () => {
    const found = findFilesInLog(['internal/ratelimit/limiter_test.go'], logs('    limiter_test.go:88: expected 429'));
    expect(found.get('internal/ratelimit/limiter_test.go')).toBe(1);
  });

  it('ignores a bare file name and a name that merely ends the same way', () => {
    const paths = ['cmd/main.go', 'pkg/limiter.go'];
    expect(findFilesInLog(paths, logs('building main.go', 'rate_limiter.go:12: boom')).size).toBe(0);
  });

  it('sees through terminal colours', () => {
    const found = findFilesInLog(['go.mod'], logs('\u001B[31mgo.mod\u001B[0m is out of date'));
    expect(found.get('go.mod')).toBe(1);
  });

  it('treats special characters in a path literally', () => {
    expect(findFilesInLog(['src/a+b.c'], logs('src/aab.c failed')).size).toBe(0);
    expect(findFilesInLog(['src/a+b.c'], logs('src/a+b.c failed')).size).toBe(1);
  });
});

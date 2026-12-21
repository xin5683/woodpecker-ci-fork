import { describe, expect, it } from 'vitest';
import {
  compactPipelineDuration,
  needsAttention,
  normalizePipelineRef,
  pipelineSearchTerms,
  showsStatusWord,
} from './pipeline-status';

describe('compactPipelineDuration', () => {
  it.each([
    [0, '0s'],
    [59, '59s'],
    [60, '1m 0s'],
    [1317, '21m 57s'],
    [3600, '1h 0m'],
    [90000, '1d 1h'],
    [-5, '0s'],
  ])('formats %s seconds without truncating', (seconds, expected) => {
    expect(compactPipelineDuration(Number(seconds))).toBe(expected);
  });
});

describe('needsAttention', () => {
  it.each(['failure', 'error', 'blocked', 'running', 'started', 'preparing'] as const)('flags %s', (status) => {
    expect(needsAttention(status)).toBe(true);
  });

  it.each(['success', 'pending', 'killed', 'declined', 'skipped'] as const)('leaves %s quiet', (status) => {
    expect(needsAttention(status)).toBe(false);
  });
});

describe('showsStatusWord', () => {
  it.each(['running', 'started', 'preparing', 'pending', 'blocked'] as const)('spells out %s', (status) => {
    expect(showsStatusWord(status)).toBe(true);
  });

  it.each(['success', 'failure', 'error', 'killed', 'declined', 'skipped'] as const)(
    'leaves %s to its icon',
    (status) => {
      expect(showsStatusWord(status)).toBe(false);
    },
  );
});

describe('pipelineSearchTerms', () => {
  it('includes familiar status words in palette search', () => {
    expect(pipelineSearchTerms('failure')).toContain('failed');
    expect(pipelineSearchTerms('failure')).toContain('failing');
    expect(pipelineSearchTerms('success')).toContain('passed');
    expect(pipelineSearchTerms('blocked')).toContain('approval');
  });
});

describe('normalizePipelineRef', () => {
  it.each([
    ['refs/tags/v2.12.0', 'v2.12.0'],
    ['refs/heads/main', 'main'],
    ['#45', '#45'],
    [undefined, ''],
  ])('uses the same compact ref in lists and the feed', (value, expected) => {
    expect(normalizePipelineRef(value)).toBe(expected);
  });
});

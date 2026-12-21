import { describe, expect, it } from 'vitest';

import { pullRequestUrl, splitIssueRefs } from './issue-refs';

const REPO = 'https://codeberg.org/arbinel/arbinel';

describe('splitIssueRefs', () => {
  it('links a trailing pull request reference', () => {
    expect(splitIssueRefs('ci: stop requiring docs (#117)', REPO, 'forgejo')).toEqual([
      { text: 'ci: stop requiring docs (' },
      { text: '#117', href: `${REPO}/issues/117` },
      { text: ')' },
    ]);
  });

  it('links several references and one at the start', () => {
    const segments = splitIssueRefs('#1 and #2', `${REPO}/`, 'github');
    expect(segments.filter((s) => s.href !== undefined).map((s) => s.href)).toEqual([
      `${REPO}/issues/1`,
      `${REPO}/issues/2`,
    ]);
    expect(segments.map((s) => s.text).join('')).toBe('#1 and #2');
  });

  it('uses GitLab issue and merge request paths', () => {
    expect(splitIssueRefs('fix #3, see !4', REPO, 'gitlab').filter((s) => s.href !== undefined)).toEqual([
      { text: '#3', href: `${REPO}/-/issues/3` },
      { text: '!4', href: `${REPO}/-/merge_requests/4` },
    ]);
  });

  it('leaves text that only looks like a reference', () => {
    for (const text of ['foo#12', 'see https://x.org/a#12', '&#123;', 'wow!4', '#abc']) {
      expect(splitIssueRefs(text, REPO, 'github')).toEqual([{ text }]);
    }
  });

  it('ignores ! outside GitLab', () => {
    expect(splitIssueRefs('see !4', REPO, 'forgejo')).toEqual([{ text: 'see !4' }]);
  });

  it('returns plain text without a repo URL or a known forge', () => {
    expect(splitIssueRefs('fix (#1)', '', 'github')).toEqual([{ text: 'fix (#1)' }]);
    expect(splitIssueRefs('fix (#1)', REPO)).toEqual([{ text: 'fix (#1)' }]);
    expect(splitIssueRefs('fix (#1)', REPO, 'bitbucket')).toEqual([{ text: 'fix (#1)' }]);
  });
});

describe('pullRequestUrl', () => {
  it('links a pull request ref on each forge', () => {
    expect(pullRequestUrl('refs/pull/12/head', REPO, 'forgejo')).toBe(`${REPO}/pulls/12`);
    expect(pullRequestUrl('refs/pull/12/head', REPO, 'gitea')).toBe(`${REPO}/pulls/12`);
    expect(pullRequestUrl('refs/pull/12/merge', REPO, 'github')).toBe(`${REPO}/pull/12`);
    expect(pullRequestUrl('refs/merge-requests/12/head', REPO, 'gitlab')).toBe(`${REPO}/-/merge_requests/12`);
    expect(pullRequestUrl('refs/pull-requests/12/from', REPO, 'bitbucket')).toBe(`${REPO}/pull-requests/12`);
  });

  it('returns nothing for other refs, unknown forges or a missing repo URL', () => {
    expect(pullRequestUrl('refs/heads/main', REPO, 'forgejo')).toBeUndefined();
    expect(pullRequestUrl('refs/pull/12/head', REPO, 'bitbucket-dc')).toBeUndefined();
    expect(pullRequestUrl('refs/pull/12/head', REPO)).toBeUndefined();
    expect(pullRequestUrl('refs/pull/12/head', '', 'forgejo')).toBeUndefined();
  });
});

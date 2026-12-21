import type { ForgeType } from '~/lib/api/types';

export interface IssueRefSegment {
  text: string;
  href?: string;
}

const TRAILING_SLASHES = /\/+$/;

// `#123` (and GitLab's `!123`) at a word boundary, so `foo#1`, `&#123;` and URL fragments stay text.
const ISSUE_REF_PATTERN = /(^|[^\w/&#!])([#!])(\d+)\b/g;

// Forges whose `#N` links to an issue or pull request under the repo URL.
// GitHub, Gitea and Forgejo redirect /issues/N to the pull request when N is one.
function refUrl(repoUrl: string, forgeType: ForgeType, sigil: string, number: string): string | undefined {
  switch (forgeType) {
    case 'github':
    case 'gitea':
    case 'forgejo':
      return sigil === '#' ? `${repoUrl}/issues/${number}` : undefined;
    case 'gitlab':
      return sigil === '#' ? `${repoUrl}/-/issues/${number}` : `${repoUrl}/-/merge_requests/${number}`;
    case 'bitbucket':
    case 'bitbucket-dc':
    case 'addon':
      return undefined;
  }
}

// splitIssueRefs cuts a pipeline title into plain text and links to the issues
// and pull requests it references. Without a repo URL or a known forge the
// title comes back as a single text segment.
export function splitIssueRefs(text: string, repoUrl?: string, forgeType?: ForgeType): IssueRefSegment[] {
  const base = repoUrl?.replace(TRAILING_SLASHES, '');
  if (base === undefined || base === '' || forgeType === undefined) {
    return [{ text }];
  }

  const segments: IssueRefSegment[] = [];
  let last = 0;
  for (const match of text.matchAll(ISSUE_REF_PATTERN)) {
    const [, prefix, sigil, number] = match;
    const href = refUrl(base, forgeType, sigil, number);
    if (href === undefined) {
      continue;
    }
    const start = match.index + prefix.length;
    const end = start + sigil.length + number.length;
    if (start > last) {
      segments.push({ text: text.slice(last, start) });
    }
    segments.push({ text: text.slice(start, end), href });
    last = end;
  }
  if (last < text.length || segments.length === 0) {
    segments.push({ text: text.slice(last) });
  }
  return segments;
}

// GitHub, Gitea and Forgejo use refs/pull/<n>/head, GitLab refs/merge-requests/<n>/head
// and Bitbucket refs/pull-requests/<n>/from.
const PULL_REQUEST_REF = /^refs\/(?:pull|merge-requests|pull-requests)\/(\d+)\//;

// pullRequestUrl links a pull request pipeline's ref to the pull request on the
// forge. It returns undefined for other refs and for forges whose pull request
// pages do not sit under the repo URL.
export function pullRequestUrl(ref: string, repoUrl?: string, forgeType?: ForgeType): string | undefined {
  const base = repoUrl?.replace(TRAILING_SLASHES, '');
  const number = PULL_REQUEST_REF.exec(ref)?.[1];
  if (base === undefined || base === '' || number === undefined || forgeType === undefined) {
    return undefined;
  }
  switch (forgeType) {
    case 'github':
      return `${base}/pull/${number}`;
    case 'gitea':
    case 'forgejo':
      return `${base}/pulls/${number}`;
    case 'gitlab':
      return `${base}/-/merge_requests/${number}`;
    case 'bitbucket':
      return `${base}/pull-requests/${number}`;
    case 'bitbucket-dc':
    case 'addon':
      return undefined;
  }
}

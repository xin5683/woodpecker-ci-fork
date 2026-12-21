import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import process from 'node:process';
import { shallowMount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import DocsLink from '~/components/atomic/DocsLink.vue';

// Resolved from the working directory rather than `import.meta.url`, which
// vitest rewrites to a non-file URL.
const webDir = ['.', 'web']
  .map((candidate) => resolve(process.cwd(), candidate))
  .find((candidate) => existsSync(join(candidate, 'src/components/atomic/DocsLink.vue')));

if (webDir === undefined) throw new Error('could not locate the web directory');

const srcDir = join(webDir, 'src');

// The docs site is built from this directory: `dev/usage/secrets.mdx` is
// served as https://docs.crowci.com/dev/usage/secrets/.
const DOCS_SITE = 'https://docs.crowci.com/';
const docsDir = resolve(webDir, '../docs/src/content/docs');

// A static `docs-url`, as `Settings` and `InputField` take it, or the static
// `url` of a `DocsLink`. A bound one cannot be read from the source and is
// covered only as far as it is built from full URLs, which the last pattern
// finds wherever they are written.
const DOCS_URL_ATTRIBUTE_RE = /(?<![:\w-])docs-url="([^"]*)"/g;
const DOCS_LINK_URL_RE = /<DocsLink\s[^>]*?(?<![:\w-])url="([^"]*)"/g;
const DOCS_SITE_URL_RE = /https:\/\/docs\.crowci\.com\/dev(?![\w-])(?:\/[\w./#-]*[\w/#])?/g;

const SOURCE_FILE_RE = /\.(?:vue|ts)$/;
const SPEC_FILE_RE = /\.spec\.ts$/;

interface Link {
  file: string;
  url: string;
}

// The `href` a `DocsLink` renders for the given `url`.
function renderedHref(url: string): string {
  return shallowMount(DocsLink, { props: { url, topic: 'topic' } }).attributes('href') ?? '';
}

function collectLinks(): Link[] {
  const links: Link[] = [];

  for (const file of readdirSync(srcDir, { recursive: true, encoding: 'utf8' }).toSorted()) {
    if (!SOURCE_FILE_RE.test(file) || SPEC_FILE_RE.test(file)) continue;

    const source = readFileSync(join(srcDir, file), 'utf8');
    const urls = new Set<string>();

    for (const pattern of [DOCS_URL_ATTRIBUTE_RE, DOCS_LINK_URL_RE]) {
      for (const match of source.matchAll(pattern)) urls.add(renderedHref(match[1]));
    }
    for (const match of source.matchAll(DOCS_SITE_URL_RE)) urls.add(match[0]);

    for (const url of urls) {
      // A link to another site cannot be checked from here.
      if (url.startsWith(DOCS_SITE)) links.push({ file, url });
    }
  }

  return links;
}

const FRONTMATTER_RE = /^---\n[\s\S]*?\n---\n/;
const FENCE_RE = /^\s*(`{3,}|~{3,})/;
const HEADING_RE = /^#{1,6}[ \t]+(\S.*)/;
const ID_ATTRIBUTE_RE = /\bid="([^"]+)"/g;
// What github-slugger drops from a heading, which is how Starlight names it.
const NOT_IN_SLUG_RE = /[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu;
const SURROUNDING_SLASHES_RE = /^\/+|\/+$/g;

// Every `#fragment` a docs page answers to: its headings and explicit ids.
function anchorsOf(page: string): Set<string> {
  const anchors = new Set<string>();
  const seen = new Map<string, number>();
  let fence: string | undefined;

  for (const line of page.replace(FRONTMATTER_RE, '').split('\n')) {
    const marker = FENCE_RE.exec(line)?.[1];
    if (marker !== undefined) {
      if (fence === undefined) fence = marker;
      else if (marker[0] === fence[0] && marker.length >= fence.length) fence = undefined;
      continue;
    }
    // A `#` line in a code block is a comment, not a heading.
    if (fence !== undefined) continue;

    for (const match of line.matchAll(ID_ATTRIBUTE_RE)) anchors.add(match[1]);

    const heading = HEADING_RE.exec(line)?.[1];
    if (heading === undefined) continue;

    const slug = heading.trim().toLowerCase().replace(NOT_IN_SLUG_RE, '').replaceAll(' ', '-');
    const count = seen.get(slug) ?? 0;
    seen.set(slug, count + 1);
    // A repeated heading gets a counter: the second `when` is `when-1`.
    anchors.add(count === 0 ? slug : `${slug}-${count}`);
  }

  return anchors;
}

// What is wrong with a link into the docs, or `undefined` if it has a target.
function problemWith(url: string): string | undefined {
  const { pathname, hash } = new URL(url);
  const page = pathname.replace(SURROUNDING_SLASHES_RE, '');
  const file = [`${page}.mdx`, `${page}.md`, `${page}/index.mdx`, `${page}/index.md`].find((candidate) =>
    existsSync(join(docsDir, candidate)),
  );

  if (file === undefined) return `no page "${page}" under docs/src/content/docs`;

  const anchor = decodeURIComponent(hash.slice(1));
  if (anchor !== '' && !anchorsOf(readFileSync(join(docsDir, file), 'utf8')).has(anchor)) {
    return `no heading "#${anchor}" in docs/src/content/docs/${file}`;
  }

  return undefined;
}

describe('docs links', () => {
  const links = collectLinks();

  // Keeps the cases below from passing because nothing was found or checked.
  it('finds the links and tells a missing target from an existing one', () => {
    expect(links.map(({ url }) => url)).toContain(`${DOCS_SITE}dev/usage/secrets`);

    expect(problemWith(`${DOCS_SITE}dev/usage/secrets/#defining-secrets`)).toBeUndefined();
    expect(problemWith(`${DOCS_SITE}dev/docs/usage/secrets`)).toBe(
      'no page "dev/docs/usage/secrets" under docs/src/content/docs',
    );
    expect(problemWith(`${DOCS_SITE}dev/usage/secrets/#no-such-heading`)).toBe(
      'no heading "#no-such-heading" in docs/src/content/docs/dev/usage/secrets.mdx',
    );
  });

  // A link to a page that does not exist opens a 404, and one to a heading that
  // does not exist the top of its page. Nothing else notices either: the docs
  // build only checks the links between its own pages.
  it.each(links.map(({ file, url }) => [file, url]))('%s links to a page that exists: %s', (_, url) => {
    expect(problemWith(url)).toBeUndefined();
  });
});

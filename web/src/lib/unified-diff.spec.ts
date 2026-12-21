import { describe, expect, it } from 'vitest';
import { diffFileStatus, parseUnifiedDiff } from './unified-diff';

describe('parseUnifiedDiff', () => {
  it('splits a unified diff into files and classifies lines', () => {
    const diff = `diff --git a/one.txt b/one.txt
index 111..222 100644
--- a/one.txt
+++ b/one.txt
@@ -1 +1 @@
-old
+new
diff --git a/src/two.ts b/src/two.ts
new file mode 100644
--- /dev/null
+++ b/src/two.ts
@@ -0,0 +1 @@
+export {};
`;

    const files = parseUnifiedDiff(diff);

    expect(files.map((file) => file.path)).toEqual(['one.txt', 'src/two.ts']);
    expect(files[0]?.lines.some((line) => line.type === 'deletion' && line.content === '-old')).toBe(true);
    expect(files[0]?.lines.some((line) => line.type === 'addition' && line.content === '+new')).toBe(true);
    expect(files[1]?.lines.some((line) => line.type === 'hunk')).toBe(true);
  });

  it('returns no files for an empty diff', () => {
    expect(parseUnifiedDiff('')).toEqual([]);
  });
});

describe('diffFileStatus', () => {
  function status(...header: string[]) {
    return diffFileStatus(parseUnifiedDiff(['diff --git a/f b/f', ...header, '@@ -1 +1 @@', '+x'].join('\n'))[0].lines);
  }

  it.each([
    ['added', ['new file mode 100644', '--- /dev/null', '+++ b/f']],
    ['deleted', ['deleted file mode 100644', '--- a/f', '+++ /dev/null']],
    ['renamed', ['similarity index 90%', 'rename from e', 'rename to f']],
    ['modified', ['--- a/f', '+++ b/f']],
  ])('reads %s from the file header', (expected, header) => {
    expect(status(...header)).toBe(expected);
  });

  it('ignores content that only looks like a header line', () => {
    const lines = parseUnifiedDiff(
      ['diff --git a/f b/f', '--- a/f', '+++ b/f', '@@ -1 +1 @@', ' new file mode 100644'].join('\n'),
    )[0].lines;
    expect(diffFileStatus(lines)).toBe('modified');
  });
});

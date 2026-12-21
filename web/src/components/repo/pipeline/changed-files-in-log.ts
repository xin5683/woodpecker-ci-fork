import type { PipelineLog } from '~/lib/api/types';
import { decode } from 'js-base64';
import { escapeRegExp } from 'lodash';

import { stripAnsi } from './log-severity';

function fileName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1);
}

/**
 * Finds where a log mentions each of the given files, by its whole path or by its
 * name followed by a line number, the way compilers and test runners report a location.
 * A bare file name is not enough: `main.go` turns up in plenty of unrelated output.
 *
 * @returns the 1-based number of the first line mentioning each file that has one
 */
export function findFilesInLog(paths: readonly string[], logs: readonly PipelineLog[]): Map<string, number> {
  const pending = paths.map((path) => {
    const name = fileName(path);
    const mention = `(?:${escapeRegExp(path)}(?![\\w-])|${escapeRegExp(name)}:\\d)`;
    return { path, name, regex: new RegExp(`(?:^|[^\\w-])${mention}`) };
  });
  const found = new Map<string, number>();

  for (const entry of logs) {
    if (found.size === pending.length) break;
    const text = stripAnsi(decode(entry.data ?? ''));
    for (const { path, name, regex } of pending) {
      if (!found.has(path) && text.includes(name) && regex.test(text)) {
        found.set(path, entry.line + 1);
      }
    }
  }
  return found;
}

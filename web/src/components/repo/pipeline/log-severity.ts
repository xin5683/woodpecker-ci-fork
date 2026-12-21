import type { LogIssueSeverity } from '~/lib/log-issues';
import { classifyLogLine } from '~/lib/log-issues';

// eslint-disable-next-line no-control-regex
const ANSI_COLOR_REGEX = /\x1B\[[0-9;:]*m/g;

// Report lines test runners and compilers print at the start of a line. Agents
// deliver most output on stdout, so the stream says little, but the anchoring and
// the exact spelling keep a path or a sentence that mentions an error from matching.
const FAILURE_REPORT_REGEX =
  /^(?:\s*--- FAIL:|FAIL(?=\s|$)|FAILED(?=\s|$)|FATAL(?=[\s:]|$)|ERROR(?=[\s:]|$)|[Ee]rror(?:\[[^\]]+\])?: |fatal: |panic: )/;

const GO_TEST_FAILURE_REGEX = /^\s*--- FAIL: /;
// `    limiter_test.go:88: expected 429`: what `t.Error` prints, indented, with a message.
const GO_TEST_ASSERTION_REGEX = /^\s+[\w./-]+\.go:\d+: \S/;
const MAX_NESTED_FAILURES = 5;
const EXPLANATION_LOOKAHEAD = 8;

/** Removes terminal colour codes, leaving the text a reader sees. */
export function stripAnsi(text: string): string {
  return text.replace(ANSI_COLOR_REGEX, '');
}

/** Classifies a step's log line, adding the failure reports `classifyLogLine` leaves plain. */
export function classifyStepLogLine(text: string, isStderr: boolean): LogIssueSeverity | null {
  const severity = classifyLogLine(text, isStderr);
  if (severity !== null) {
    return severity;
  }
  return FAILURE_REPORT_REGEX.test(stripAnsi(text)) ? 'error' : null;
}

/**
 * Finds the assertion that explains a `go test` failure report in the lines after it,
 * passing over the reports of its subtests. Anything else ends the search: a line that
 * merely follows a failure says nothing about its cause, so most tools report none.
 * Returns its position in `following`.
 */
function explanationIndex(failureLine: string, following: readonly string[]): number {
  if (!GO_TEST_FAILURE_REGEX.test(failureLine)) {
    return -1;
  }
  for (const [index, line] of following.slice(0, MAX_NESTED_FAILURES + 1).entries()) {
    if (GO_TEST_ASSERTION_REGEX.test(line)) {
      return index;
    }
    if (!GO_TEST_FAILURE_REGEX.test(line)) {
      return -1;
    }
  }
  return -1;
}

/** The text of the line explaining a failure report, when the lines after it have one. */
export function failureExplanation(failureLine: string, following: readonly string[]): string | undefined {
  return following[explanationIndex(failureLine, following)]?.trim();
}

export interface FailureLocation<T> {
  /** The first line classified as an error. */
  failure: T;
  /** The line that says what went wrong: the explanation when there is one, else the failure. */
  cause: T;
  /** The plain text of the explanation, when the log has one. */
  explanation?: string;
}

/**
 * Picks the line a failed step's log blames, so the page header and the log itself
 * always point at the same one. `plainText` returns a line as a reader sees it.
 */
export function locateFailure<T>(
  lines: readonly T[],
  isError: (line: T) => boolean,
  plainText: (line: T) => string,
): FailureLocation<T> | undefined {
  const index = lines.findIndex((line) => isError(line) && plainText(line).trim().length > 0);
  if (index === -1) {
    return undefined;
  }
  const failure = lines[index];
  const after = lines.slice(index + 1, index + 1 + EXPLANATION_LOOKAHEAD);
  const offset = explanationIndex(
    plainText(failure),
    after.map((line) => plainText(line).trimEnd()),
  );
  return offset === -1
    ? { failure, cause: failure }
    : { failure, cause: after[offset], explanation: plainText(after[offset]).trim() };
}

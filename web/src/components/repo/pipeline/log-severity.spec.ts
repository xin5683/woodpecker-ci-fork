import { describe, expect, it } from 'vitest';
import { classifyStepLogLine, failureExplanation, locateFailure } from './log-severity';

describe('classifyStepLogLine', () => {
  it.each([
    '--- FAIL: TestRateLimiter_SlidingWindow (0.32s)',
    '    --- FAIL: TestRateLimiter_SlidingWindow/burst (0.01s)',
    'FAIL',
    'FAIL\tgit.acme.dev/api-gateway/internal/ratelimit\t0.402s',
    'FAILED tests/test_limiter.py::test_window - assert 200 == 429',
    '\x1B[31mERROR\x1B[0m    git.acme.dev/api-gateway/internal/ratelimit 0.402s',
    'ERROR: failed to solve: process "/bin/sh -c make" did not complete',
    'FATAL: password authentication failed',
    'Error: Cannot find module ./limiter',
    'error: could not compile `gateway`',
    'error[E0308]: mismatched types',
    'fatal: repository not found',
    'panic: runtime error: index out of range',
  ])('marks %j as an error on stdout', (line) => {
    expect(classifyStepLogLine(line, false)).toBe('error');
  });

  it.each([
    'chunks/error-banner.js  12.4 kB',
    'internal/error/handler.go:12: note',
    'ok   git.acme.dev/api-gateway/internal/error 1.104s',
    'compiling error.rs',
    'error.log rotated',
    'ERROR_COUNT=0',
    'no errors found',
    'retrying after an error from upstream',
    '+ echo "error: not a real failure"',
    'Failed to fetch optional metadata, continuing',
    'FAILURE_THRESHOLD=3',
  ])('leaves %j plain', (line) => {
    expect(classifyStepLogLine(line, false)).toBeNull();
  });

  it('keeps the shared classifier in charge of warnings and stderr', () => {
    expect(classifyStepLogLine('warning: 1 test failed, 214 passed', false)).toBe('warning');
    expect(classifyStepLogLine('connection failed', true)).toBe('error');
    expect(classifyStepLogLine('connection failed', false)).toBeNull();
  });
});

describe('failureExplanation', () => {
  const failure = '--- FAIL: TestLimiter (0.32s)';

  it('takes the assertion that follows a failed go test', () => {
    expect(failureExplanation(failure, ['    limiter_test.go:88: expected 429, got 200', 'FAIL'])).toBe(
      'limiter_test.go:88: expected 429, got 200',
    );
  });

  it('accepts a path in the location', () => {
    expect(failureExplanation(failure, ['    internal/rate/limiter_test.go:7: boom'])).toBe(
      'internal/rate/limiter_test.go:7: boom',
    );
  });

  it('passes over the reports of subtests', () => {
    const following = ['    --- FAIL: TestLimiter/burst (0.01s)', '        limiter_test.go:12: burst too small'];
    expect(failureExplanation(failure, following)).toBe('limiter_test.go:12: burst too small');
  });

  it.each([
    ['a report that only names the next step', ['FAIL']],
    ['ordinary output', ['    connecting to redis']],
    ['a location without a message', ['    limiter_test.go:88: ']],
    ['a location that is not indented', ['limiter_test.go:88: expected 429']],
    ['a location in another language', ['    limiter.py:88: expected 429']],
    ['a blank line before the assertion', ['', '    limiter_test.go:88: expected 429']],
    ['output before the assertion', ['    starting', '    limiter_test.go:88: expected 429']],
    ['no following lines', []],
  ])('finds nothing in %s', (_case, following) => {
    expect(failureExplanation(failure, following)).toBeUndefined();
  });

  it('only reads under a go test report', () => {
    const following = ['    limiter_test.go:88: expected 429'];
    expect(failureExplanation('Error: boom', following)).toBeUndefined();
    expect(failureExplanation('FAIL', following)).toBeUndefined();
  });

  it('gives up after a run of subtest reports', () => {
    const reports = Array.from<string>({ length: 6 }).fill('    --- FAIL: TestLimiter/burst (0.01s)');
    expect(failureExplanation(failure, [...reports, '    limiter_test.go:88: boom'])).toBeUndefined();
  });
});

describe('locateFailure', () => {
  const lines = (...texts: string[]) => texts.map((text) => ({ text, isError: /FAIL|ERROR/.test(text) }));
  const locate = (input: ReturnType<typeof lines>) =>
    locateFailure(
      input,
      (line) => line.isError,
      (line) => line.text,
    );

  it('blames the assertion that explains a test failure', () => {
    const input = lines('ok  pkg', '--- FAIL: TestA (0.1s)', '    a_test.go:8: want 1', 'ERROR pkg', 'FAIL');

    expect(locate(input)).toEqual({
      failure: input[1],
      cause: input[2],
      explanation: 'a_test.go:8: want 1',
    });
  });

  it('passes over nested subtest reports', () => {
    const input = lines('--- FAIL: TestA', '    --- FAIL: TestA/b', '        a_test.go:8: want 1');

    expect(locate(input)?.cause).toBe(input[2]);
  });

  it('blames the first error when nothing explains it', () => {
    const input = lines('building', 'ERROR out of memory', 'FAIL');

    expect(locate(input)).toEqual({ failure: input[1], cause: input[1] });
  });

  it('finds nothing in a log without errors', () => {
    expect(locate(lines('ok  pkg'))).toBeUndefined();
  });
});

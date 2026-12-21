import { describe, expect, it } from 'vitest';

import { appLoginRedirect, parseAppLoginRequest } from './appLogin';

const challenge = 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM';

describe('parseAppLoginRequest', () => {
  it('reads a complete request', () => {
    expect(
      parseAppLoginRequest({
        state: 's1',
        code_challenge: challenge,
        code_challenge_method: 'S256',
        device: ' iPhone ',
      }),
    ).toEqual({ state: 's1', codeChallenge: challenge, device: 'iPhone' });
  });

  it.each([
    ['no state', { code_challenge: challenge, code_challenge_method: 'S256' }],
    ['plain method', { state: 's', code_challenge: challenge, code_challenge_method: 'plain' }],
    ['no method', { state: 's', code_challenge: challenge }],
    ['short challenge', { state: 's', code_challenge: 'abc', code_challenge_method: 'S256' }],
    ['padded challenge', { state: 's', code_challenge: `${challenge}=`, code_challenge_method: 'S256' }],
  ])('rejects a request with %s', (_, query) => {
    expect(parseAppLoginRequest(query)).toBeUndefined();
  });
});

describe('appLoginRedirect', () => {
  it('always targets the app callback and encodes the parameters', () => {
    expect(appLoginRedirect({ code: 'a b', state: 'x&y' })).toBe('crowci://auth?code=a+b&state=x%26y');
  });
});

import type { LocationQuery } from 'vue-router';

// The mobile app's callback. It is fixed, so a sign-in link cannot send the
// code anywhere else.
export const APP_LOGIN_CALLBACK = 'crowci://auth';

// An S256 code challenge is an unpadded base64url SHA-256 digest.
const codeChallengePattern = /^[\w-]{43}$/;

export interface AppLoginRequest {
  state: string;
  codeChallenge: string;
  device: string;
}

function single(value: LocationQuery[string] | undefined): string {
  const v = Array.isArray(value) ? value[0] : value;
  return typeof v === 'string' ? v : '';
}

/**
 * Reads the app sign-in request from the page query, or returns undefined when
 * it lacks the state or an S256 code challenge.
 */
export function parseAppLoginRequest(query: LocationQuery): AppLoginRequest | undefined {
  const state = single(query.state);
  const codeChallenge = single(query.code_challenge);
  if (state === '' || single(query.code_challenge_method) !== 'S256' || !codeChallengePattern.test(codeChallenge)) {
    return undefined;
  }
  return { state, codeChallenge, device: single(query.device).trim() };
}

/** Builds the callback URL that hands the result back to the app. */
export function appLoginRedirect(params: Record<string, string>): string {
  return `${APP_LOGIN_CALLBACK}?${new URLSearchParams(params).toString()}`;
}

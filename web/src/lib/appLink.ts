const IOS_RE = /iPhone|iPad|iPod/;

/** Whether the browser runs on an iPhone or iPad. An iPad asks for desktop sites as a Mac, but only an iPad has a touch screen. */
export function isIOS(nav: Pick<Navigator, 'userAgent' | 'maxTouchPoints'> = navigator): boolean {
  return IOS_RE.test(nav.userAgent) || (nav.userAgent.includes('Macintosh') && nav.maxTouchPoints > 1);
}

/** Wraps a Crow link in the forwarding page at `base`, in the same form as `applink.Wrap` on the server. */
export function wrapAppLink(base: string, link: string): string {
  return `${base.replace(/#+$/, '')}#u=${encodeURIComponent(link)}`;
}

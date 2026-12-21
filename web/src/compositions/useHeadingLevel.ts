import { inject, provide } from 'vue';
import type { InjectionKey } from 'vue';

const headingLevelKey: InjectionKey<number> = Symbol('heading-level');

// The level the next heading in the current subtree takes, so a shared component
// such as a card keeps the outline contiguous wherever it is rendered.
export function useHeadingLevel(): number {
  return inject(headingLevelKey, 2);
}

export function provideHeadingLevel(level: number): void {
  provide(headingLevelKey, level);
}

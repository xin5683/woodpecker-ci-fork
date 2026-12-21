import { markRaw, ref } from 'vue';
import type { Ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';

import type { IconNames } from '~/components/atomic/Icon.types';

import { provide, requiredInject } from './useInjectProvide';

export interface Tab {
  id: symbol;
  // The tab's own place in the template, which is what makes the order the declared one.
  anchor?: HTMLElement;
  to: RouteLocationRaw;
  title: string;
  count?: number;
  icon?: IconNames;
  iconSize?: string;
  iconClass?: string;
  matchChildren?: boolean;
}

export interface TabsContext {
  tabs: Ref<Tab[]>;
  registerTab: (tab: Tab) => void;
  unregisterTab: (id: symbol) => void;
  updateTab: (id: symbol, update: Omit<Tab, 'id' | 'anchor'>) => void;
}

function precedes(a: Tab, b: Tab): boolean {
  if (!a.anchor || !b.anchor) return false;
  return (a.anchor.compareDocumentPosition(b.anchor) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
}

export function useTabsProvider() {
  const tabs = ref<Tab[]>([]);

  function registerTab(tab: Tab) {
    const entry = { ...tab, anchor: tab.anchor && markRaw(tab.anchor) };
    const next = tabs.value.findIndex((other) => precedes(entry, other));
    tabs.value.splice(next === -1 ? tabs.value.length : next, 0, entry);
  }

  function unregisterTab(id: symbol) {
    tabs.value = tabs.value.filter((tab) => tab.id !== id);
  }

  function updateTab(id: symbol, update: Omit<Tab, 'id' | 'anchor'>) {
    const tab = tabs.value.find((entry) => entry.id === id);
    if (tab) Object.assign(tab, update);
  }

  provide('tabs', { tabs, registerTab, unregisterTab, updateTab });
}

export function useTabsClient() {
  return requiredInject('tabs');
}

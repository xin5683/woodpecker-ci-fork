export { default as Tabs } from './Tabs.vue';
export { default as TabsContent } from './TabsContent.vue';
export { default as TabsList } from './TabsList.vue';
export { default as TabsTrigger } from './TabsTrigger.vue';

// One tab look for the page tabs of the scaffold and the in-page tabs: an underlined
// label, with the hover state on an inner pill.
export const tabItemClass =
  'group/tab flex shrink-0 cursor-pointer items-center whitespace-nowrap border-b-2 border-transparent py-1 text-muted-foreground transition-colors first:*:pl-0 hover:text-foreground focus-visible:outline-none';
export const tabItemActiveClass = 'border-primary! text-foreground!';
export const tabLabelClass =
  'ui-label flex w-full flex-row items-center justify-center gap-1 sm:gap-2 rounded-md px-1.5 py-1 sm:px-2 text-sm group-focus-visible/tab:ring-2 group-focus-visible/tab:ring-ring';

/**
 * Classes for the wrapper of a row's secondary control, on a row marked `group/row`.
 *
 * With a mouse the control takes no room until the row is hovered or holds focus,
 * so the name keeps the width. A touch screen has no hover, so it stays visible there.
 */
export const REVEAL_ON_ROW_HOVER =
  'inline-flex shrink-0 overflow-hidden pointer-fine:w-0 pointer-fine:opacity-0 pointer-fine:group-hover/row:w-auto pointer-fine:group-hover/row:opacity-100 pointer-fine:group-focus-within/row:w-auto pointer-fine:group-focus-within/row:opacity-100';

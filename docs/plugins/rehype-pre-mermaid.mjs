// Turns ```mermaid code blocks into <pre class="mermaid"> so the mermaid
// script loaded in the page head renders them in the browser.
// This replaces rehype-mermaid's `pre-mermaid` strategy, the only one used here,
// and drops its headless browser dependency.

/** @param {any} node */
function textOf(node) {
  if (node.type === 'text') return node.value;
  return (node.children ?? []).map(textOf).join('');
}

/** @param {any} node */
function isMermaidCode(node) {
  if (node?.type !== 'element' || node.tagName !== 'code') return false;
  const className = node.properties?.className;
  return Array.isArray(className) && className.includes('language-mermaid');
}

/** @param {any} node */
function transform(node) {
  for (const child of node.children ?? []) {
    if (child.type === 'element' && child.tagName === 'pre') {
      const code = child.children?.find((c) => c.type === 'element');
      if (isMermaidCode(code)) {
        child.properties = { className: ['mermaid'] };
        child.children = [{ type: 'text', value: textOf(code) }];
        continue;
      }
    }
    transform(child);
  }
}

export default function rehypePreMermaid() {
  return (/** @type {any} */ tree) => transform(tree);
}

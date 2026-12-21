import type { GraphBlock, GraphVariant } from '~/lib/pipeline-graph-model';
import type { GraphState } from '~/lib/pipeline-graph-state';

export interface GraphFilter {
  // Matched case-insensitively against step, block and workflow names and `key=value` of the matrix environ.
  query: string;
  // 'all' or a block key.
  workflow: 'all' | string;
  // Only steps in this state match.
  spotlight: GraphState | null;
}

export interface GraphMatch {
  // Pids of the matching steps.
  steps: Set<number>;
  // Keys of the blocks containing at least one matching step.
  blocks: Set<string>;
}

function variantMatches(block: GraphBlock, variant: GraphVariant, query: string): boolean {
  return (
    block.name.toLowerCase().includes(query) ||
    variant.workflow.name.toLowerCase().includes(query) ||
    Object.entries(variant.workflow.environ ?? {}).some(([key, value]) =>
      `${key}=${value}`.toLowerCase().includes(query),
    )
  );
}

/**
 * Returns the steps that stay undimmed, or null when no filter is active.
 * A step matches when the query hits the step, its block or its variant, it
 * belongs to the selected block and it is in the spotlighted state.
 */
export function matchGraph(blocks: GraphBlock[], filter: GraphFilter): GraphMatch | null {
  if (filter.query === '' && filter.workflow === 'all' && filter.spotlight === null) {
    return null;
  }
  const query = filter.query.toLowerCase();
  const match: GraphMatch = { steps: new Set(), blocks: new Set() };
  for (const block of blocks) {
    if (filter.workflow !== 'all' && block.key !== filter.workflow) {
      continue;
    }
    for (const variant of block.variants) {
      const variantHit = query === '' || variantMatches(block, variant, query);
      for (const cell of variant.cells) {
        if (filter.spotlight !== null && cell.state !== filter.spotlight) {
          continue;
        }
        if (variantHit || cell.step.name.toLowerCase().includes(query)) {
          match.steps.add(cell.step.pid);
          match.blocks.add(block.key);
        }
      }
    }
  }
  return match;
}

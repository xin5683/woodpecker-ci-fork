import { describe, expect, it } from 'vitest';

import type { GridPosition, LayoutStep } from '~/lib/pipeline-graph-layout';
import { GRID, cellOrigin, layoutSteps, routeEdges, variantSize } from '~/lib/pipeline-graph-layout';

const PATH_COMMAND = /([MHVQ])([^MHVQ]*)/g;
const WHITESPACE = /\s+/;

// The points an edge path passes through; a corner curve is approximated by its end point.
function pathPoints(d: string): { x: number; y: number }[] {
  const points: { x: number; y: number }[] = [];
  let x = 0;
  let y = 0;
  for (const [, command, args] of d.matchAll(PATH_COMMAND)) {
    const values = args.trim().split(WHITESPACE).map(Number);
    if (command === 'M') [x, y] = values;
    else if (command === 'H') [x] = values;
    else if (command === 'V') [y] = values;
    else [x, y] = values.slice(2);
    points.push({ x, y });
  }
  return points;
}

// Whether any point on the polyline lies strictly inside the card at the position.
function entersCard(d: string, position: GridPosition): boolean {
  const { x: left, y: top } = cellOrigin(position);
  const right = left + GRID.cardWidth;
  const bottom = top + GRID.cardHeight;
  const points = pathPoints(d);
  for (let i = 1; i < points.length; i++) {
    const a = points[i - 1];
    const b = points[i];
    for (let s = 0; s <= 100; s++) {
      const px = a.x + ((b.x - a.x) * s) / 100;
      const py = a.y + ((b.y - a.y) * s) / 100;
      if (px > left && px < right && py > top && py < bottom) return true;
    }
  }
  return false;
}

describe('pipeline-graph-layout', () => {
  // The pipeline from the forum screenshot.
  const steps: LayoutStep[] = [
    { id: 1, name: 'clone', dependsOn: [] },
    { id: 2, name: 'restore-cache', dependsOn: ['clone'] },
    { id: 3, name: 'dummy-web', dependsOn: ['clone'] },
    { id: 4, name: 'vendor', dependsOn: ['restore-cache'] },
    { id: 5, name: 'test', dependsOn: ['vendor', 'dummy-web'] },
    { id: 6, name: 'sqlite', dependsOn: ['vendor'] },
    { id: 7, name: 'save-cache', dependsOn: ['test'] },
  ];

  it('places steps in columns by longest dependency path and rows by their dependencies', () => {
    expect(layoutSteps(steps)).toEqual(
      new Map([
        [1, { column: 0, row: 0 }],
        [2, { column: 1, row: 0 }],
        [3, { column: 1, row: 1 }],
        [4, { column: 2, row: 0 }],
        [5, { column: 3, row: 1 }],
        [6, { column: 3, row: 0 }],
        [7, { column: 4, row: 1 }],
      ]),
    );
  });

  it('keeps steps without dependencies in input order', () => {
    const p = layoutSteps([
      { id: 1, name: 'a', dependsOn: [] },
      { id: 2, name: 'b', dependsOn: [] },
    ]);
    expect(p.get(2)).toEqual({ column: 0, row: 1 });
  });

  it('ignores dependencies on steps that are not in the list', () => {
    expect(layoutSteps([{ id: 1, name: 'a', dependsOn: ['gone'] }]).get(1)).toEqual({ column: 0, row: 0 });
  });

  it('places steps in a dependency cycle without recursing forever', () => {
    const p = layoutSteps([
      { id: 1, name: 'a', dependsOn: ['b'] },
      { id: 2, name: 'b', dependsOn: ['a'] },
    ]);
    expect(p.size).toBe(2);
  });

  describe('routeEdges', () => {
    const chain = (length: number) =>
      new Map(Array.from({ length }, (_, column) => [column, { column, row: 0 }] as const));
    const verticals = (path: string) => [...path.matchAll(/Q(-?[\d.]+) /g)].map((match) => Number(match[1]));
    const lanesOf = (path: string) => [...path.matchAll(/H-?[\d.]+Q/g)].length;

    it('draws a straight line between neighbours on a row', () => {
      const { paths, lanes } = routeEdges(chain(2), [{ from: 0, to: 1 }]);
      expect(paths.get('0-1')).toBe('M152 19H184');
      expect(lanes).toBe(0);
    });

    it('turns in the gap before the target', () => {
      const positions = new Map([
        [0, { column: 0, row: 0 }],
        [1, { column: 1, row: 1 }],
      ]);
      const path = routeEdges(positions, [{ from: 0, to: 1 }]).paths.get('0-1');
      expect(path).toContain('Q168');
    });

    it('runs along its row when nothing is in between', () => {
      const positions = new Map([
        [0, { column: 0, row: 0 }],
        [1, { column: 2, row: 0 }],
      ]);
      expect(routeEdges(positions, [{ from: 0, to: 1 }]).paths.get('0-1')).toBe('M152 19H368');
    });

    it('gives each edge into a converging step its own lane and line', () => {
      const edges = [0, 1, 2, 3].map((from) => ({ from, to: 4 }));
      const { paths, lanes } = routeEdges(chain(5), edges);
      expect(lanes).toBe(3);
      const laneYs = [0, 1, 2].map((from) => {
        const path = paths.get(`${from}-4`)!;
        expect(lanesOf(path)).toBeGreaterThan(0);
        return Math.max(...[...path.matchAll(/ (\d+(?:\.\d+)?)(?:[HVQ]|$)/g)].map((match) => Number(match[1])));
      });
      expect(new Set(laneYs).size).toBe(3);
      const lines = [0, 1, 2].map((from) => verticals(paths.get(`${from}-4`)!).at(-1));
      expect(new Set(lines).size).toBe(3);
    });

    it('shares a lane only between edges that do not overlap', () => {
      const { lanes } = routeEdges(chain(6), [
        { from: 0, to: 2 },
        { from: 3, to: 5 },
      ]);
      expect(lanes).toBe(1);
    });

    it('keeps long edges inside the box', () => {
      const edges = [0, 1, 2].map((from) => ({ from, to: 4 }));
      const { paths, lanes } = routeEdges(chain(5), edges);
      const { height } = variantSize(5, 1, lanes);
      for (const path of paths.values()) {
        const ys = [...path.matchAll(/V(\d+)/g)].map((match) => Number(match[1]));
        expect(Math.max(...ys, 0)).toBeLessThan(height);
      }
    });

    it('gives different targets in one gap their own vertical line', () => {
      const positions = new Map([
        [0, { column: 0, row: 0 }],
        [1, { column: 0, row: 1 }],
        [2, { column: 1, row: 1 }],
        [3, { column: 1, row: 2 }],
      ]);
      const { paths } = routeEdges(positions, [
        { from: 0, to: 2 },
        { from: 1, to: 3 },
      ]);
      expect(verticals(paths.get('0-2')!)[0]).not.toBe(verticals(paths.get('1-3')!)[0]);
    });

    it('never runs behind a card', () => {
      const steps: LayoutStep[] = [
        { id: 1, name: 'a', dependsOn: [] },
        { id: 2, name: 'b', dependsOn: ['a'] },
        { id: 3, name: 'c', dependsOn: ['a'] },
        { id: 4, name: 'd', dependsOn: ['b', 'c'] },
        { id: 5, name: 'e', dependsOn: ['d', 'a'] },
        { id: 6, name: 'f', dependsOn: ['e', 'b', 'c'] },
      ];
      const positions = layoutSteps(steps);
      const edges = steps.flatMap((step) =>
        step.dependsOn.map((name) => ({ from: steps.find((other) => other.name === name)!.id, to: step.id })),
      );
      const { paths } = routeEdges(positions, edges);
      expect(paths.size).toBe(edges.length);
      for (const path of paths.values()) {
        for (const position of positions.values()) expect(entersCard(path, position)).toBe(false);
      }
    });

    it('still draws an edge of a dependency cycle', () => {
      const positions = new Map([
        [0, { column: 0, row: 0 }],
        [1, { column: 1, row: 0 }],
      ]);
      const { paths } = routeEdges(positions, [{ from: 1, to: 0 }]);
      expect(paths.get('1-0')).toBeTruthy();
    });
  });

  it('sizes a variant box with room for its lanes below the last row', () => {
    expect(variantSize(3, 2)).toEqual({
      width: 3 * GRID.cardWidth + 2 * GRID.columnGap,
      height: 2 * GRID.cardHeight + 2 * GRID.rowGap,
    });
  });
});

export interface LayoutStep {
  id: number;
  name: string;
  dependsOn: string[];
}

export interface GridPosition {
  column: number;
  row: number;
}

export const GRID = { cardWidth: 152, cardHeight: 38, columnGap: 32, rowGap: 10 } as const;

export interface RoutableEdge {
  from: number;
  to: number;
}

export interface RoutedEdges {
  // The path of each edge, by `edgeKey`.
  paths: Map<string, string>;
  // How many lanes the long edges take below the cards.
  lanes: number;
}

const CORNER_RADIUS = 7;
const LANE_STEP = 10;
const GAP_LINE_STEP = 6;

export function edgeKey({ from, to }: RoutableEdge): string {
  return `${from}-${to}`;
}

export function layoutSteps(steps: LayoutStep[]): Map<number, GridPosition> {
  const byName = new Map<string, LayoutStep>();
  for (const step of steps) {
    byName.set(step.name, step);
  }
  const knownDeps = (step: LayoutStep): LayoutStep[] =>
    step.dependsOn.map((name) => byName.get(name)).filter((dep): dep is LayoutStep => dep !== undefined);

  // Column: longest dependency path; a step reached again while computing counts as column 0 (cycle guard).
  const columns = new Map<number, number>();
  const inProgress = new Set<number>();
  const columnOf = (step: LayoutStep): number => {
    const known = columns.get(step.id);
    if (known !== undefined) return known;
    if (inProgress.has(step.id)) return 0;
    inProgress.add(step.id);
    const deps = knownDeps(step);
    const column = deps.length === 0 ? 0 : 1 + Math.max(...deps.map(columnOf));
    inProgress.delete(step.id);
    columns.set(step.id, column);
    return column;
  };

  const byColumn: LayoutStep[][] = [];
  for (const step of steps) {
    const column = columnOf(step);
    (byColumn[column] ??= []).push(step);
  }

  const positions = new Map<number, GridPosition>();
  byColumn.forEach((members, column) => {
    const ranked = members
      .map((step) => {
        const rows = knownDeps(step)
          .map((dep) => positions.get(dep.id)?.row)
          .filter((row): row is number => row !== undefined);
        const barycentre = rows.length === 0 ? 0 : rows.reduce((a, b) => a + b, 0) / rows.length;
        return { step, barycentre };
      })
      .toSorted((a, b) => a.barycentre - b.barycentre);

    let previousRow = -1;
    for (const { step, barycentre } of ranked) {
      const row = Math.max(previousRow + 1, Math.round(barycentre));
      positions.set(step.id, { column, row });
      previousRow = row;
    }
  });

  return positions;
}

export function cellOrigin(position: GridPosition): { x: number; y: number } {
  return {
    x: position.column * (GRID.cardWidth + GRID.columnGap),
    y: position.row * (GRID.cardHeight + GRID.rowGap),
  };
}

interface Point {
  x: number;
  y: number;
}

// An orthogonal polyline with its corners rounded by quadratic curves.
function roundedPath(points: Point[]): string {
  const parts = [`M${points[0].x} ${points[0].y}`];
  const segment = (p: Point, horizontal: boolean) => (horizontal ? `H${p.x}` : `V${p.y}`);
  for (let i = 1; i < points.length - 1; i++) {
    const [prev, corner, next] = [points[i - 1], points[i], points[i + 1]];
    const inHorizontal = prev.y === corner.y;
    const inLength = Math.abs(inHorizontal ? corner.x - prev.x : corner.y - prev.y);
    const outLength = Math.abs(inHorizontal ? next.y - corner.y : next.x - corner.x);
    const r = Math.min(CORNER_RADIUS, inLength / 2, outLength / 2);
    const inSign = Math.sign(inHorizontal ? corner.x - prev.x : corner.y - prev.y);
    const outSign = Math.sign(inHorizontal ? next.y - corner.y : next.x - corner.x);
    const entry = inHorizontal ? { x: corner.x - inSign * r, y: corner.y } : { x: corner.x, y: corner.y - inSign * r };
    const exit = inHorizontal ? { x: corner.x, y: corner.y + outSign * r } : { x: corner.x + outSign * r, y: corner.y };
    parts.push(segment(entry, inHorizontal), `Q${corner.x} ${corner.y} ${exit.x} ${exit.y}`);
  }
  const last = points.at(-1)!;
  const beforeLast = points.at(-2)!;
  parts.push(segment(last, beforeLast.y === last.y));
  return parts.join('');
}

// Drops points that repeat the previous one or lie on a straight line through their neighbours.
function simplify(points: Point[]): Point[] {
  const unique = points.filter((p, i) => i === 0 || p.x !== points[i - 1].x || p.y !== points[i - 1].y);
  return unique.filter((p, i) => {
    if (i === 0 || i === unique.length - 1) return true;
    const prev = unique[i - 1];
    const next = unique[i + 1];
    return !((prev.x === p.x && p.x === next.x) || (prev.y === p.y && p.y === next.y));
  });
}

/**
 * Returns the pixel size of a variant's box, with room below the last row for the lanes
 * that long edges run in.
 */
export function variantSize(columns: number, rows: number, lanes = 0): { width: number; height: number } {
  return {
    width: columns * GRID.cardWidth + (columns - 1) * GRID.columnGap,
    height: rows * GRID.cardHeight + rows * GRID.rowGap + lanes * LANE_STEP,
  };
}

function gapCentre(gap: number): number {
  return (gap + 1) * (GRID.cardWidth + GRID.columnGap) - GRID.columnGap / 2;
}

/**
 * Routes every edge so that it can be followed on its own. An edge runs along its source
 * row and turns in the gap before the target column, each target with its own vertical
 * line. When a card sits on the source row in between, the edge drops to a lane of its
 * own below the cards instead, so that long edges never pile up on one line.
 */
export function routeEdges(positions: Map<number, GridPosition>, edges: RoutableEdge[]): RoutedEdges {
  const located = edges.flatMap((edge) => {
    const from = positions.get(edge.from);
    const to = positions.get(edge.to);
    return from && to ? [{ edge, from, to }] : [];
  });
  const occupied = new Set([...positions.values()].map(({ column, row }) => `${column}:${row}`));
  const isBlocked = ({ from, to }: (typeof located)[number]) => {
    if (to.column <= from.column) return true;
    for (let column = from.column + 1; column < to.column; column++) {
      if (occupied.has(`${column}:${from.row}`)) return true;
    }
    return false;
  };

  // A lane is shared only by edges whose spans do not overlap.
  const long = located.filter(isBlocked).toSorted((a, b) => a.from.column - b.from.column || a.to.column - b.to.column);
  const laneEnds: number[] = [];
  const laneOf = new Map<RoutableEdge, number>();
  for (const { edge, from, to } of long) {
    const free = laneEnds.findIndex((end) => end <= from.column);
    const lane = free === -1 ? laneEnds.length : free;
    laneEnds[lane] = Math.max(to.column, from.column + 1);
    laneOf.set(edge, lane);
  }

  // Each user of a column gap gets its own vertical line in that gap.
  const gapUsers = new Map<number, string[]>();
  const useGap = (gap: number, user: string) => {
    const users = gapUsers.get(gap) ?? [];
    if (!users.includes(user)) users.push(user);
    gapUsers.set(gap, users);
  };
  const plain = located.filter((route) => !laneOf.has(route.edge));
  for (const { edge, from, to } of plain.toSorted((a, b) => a.to.row - b.to.row)) {
    if (from.row !== to.row) useGap(to.column - 1, `to:${edge.to}`);
  }
  for (const { edge, from, to } of long) {
    useGap(from.column, `down:${edgeKey(edge)}`);
    useGap(to.column - 1, `up:${edgeKey(edge)}`);
  }
  const gapLine = (gap: number, user: string) => {
    const users = gapUsers.get(gap) ?? [];
    const step = users.length > 1 ? Math.min(GAP_LINE_STEP, (GRID.columnGap - 8) / (users.length - 1)) : 0;
    return gapCentre(gap) + (users.indexOf(user) - (users.length - 1) / 2) * step;
  };

  const rows = Math.max(0, ...[...positions.values()].map((position) => position.row + 1));
  const lanesTop = rows * (GRID.cardHeight + GRID.rowGap);
  const paths = new Map<string, string>();
  for (const { edge, from, to } of located) {
    const source = cellOrigin(from);
    const target = cellOrigin(to);
    const start = { x: source.x + GRID.cardWidth, y: source.y + GRID.cardHeight / 2 };
    const end = { x: target.x, y: target.y + GRID.cardHeight / 2 };
    const lane = laneOf.get(edge);
    let points: Point[];
    if (lane !== undefined) {
      const y = lanesTop + lane * LANE_STEP;
      const down = gapLine(from.column, `down:${edgeKey(edge)}`);
      const up = gapLine(to.column - 1, `up:${edgeKey(edge)}`);
      points = [start, { x: down, y: start.y }, { x: down, y }, { x: up, y }, { x: up, y: end.y }, end];
    } else if (from.row === to.row) {
      points = [start, end];
    } else {
      const x = gapLine(to.column - 1, `to:${edge.to}`);
      points = [start, { x, y: start.y }, { x, y: end.y }, end];
    }
    paths.set(edgeKey(edge), roundedPath(simplify(points)));
  }
  return { paths, lanes: laneEnds.length };
}

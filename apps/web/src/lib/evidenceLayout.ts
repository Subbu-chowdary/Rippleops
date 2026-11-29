export type Point = { x: number; y: number };

/**
 * Positions (in percent of the canvas) for an answer's evidence path: nodes run left to right along a gentle
 * zig-zag, so a path of any length stays readable inside a fluid 16:10 canvas without fixed pixel sizes.
 */
export function layoutPath(count: number): Point[] {
  if (count <= 0) return [];
  if (count === 1) return [{ x: 50, y: 50 }];
  const left = 12;
  const span = 76;
  return Array.from({ length: count }, (_, i) => ({ x: left + (span * i) / (count - 1), y: i % 2 === 0 ? 34 : 66 }));
}

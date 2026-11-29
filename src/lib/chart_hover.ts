/**
 * Maps a pointer ratio (0..1 across the plot) to the nearest data index.
 * Ratios outside the plot clamp to the first or last point.
 */
export function nearestIndex(ratio: number, count: number): number {
  if (count <= 1) {
    return 0;
  }

  const clamped = Math.min(1, Math.max(0, ratio));
  return Math.round(clamped * (count - 1));
}

/**
 * Percentage of the plot width for a tooltip anchor, clamped so the box stays
 * inside the card at both ends.
 */
export function tooltipPercent(index: number, count: number, edge = 10): number {
  if (count <= 1) {
    return 50;
  }

  const raw = (index / (count - 1)) * 100;
  return Math.min(100 - edge, Math.max(edge, raw));
}

export type TooltipAlign = "start" | "center" | "end";

/**
 * Anchoring for the tooltip: near the edges it flips so a wide box cannot
 * leave the card, whatever its pixel width.
 */
export function tooltipAlign(index: number, count: number): TooltipAlign {
  if (count <= 1) {
    return "center";
  }

  const ratio = Math.min(1, Math.max(0, index / (count - 1)));
  if (ratio <= 0.15) {
    return "start";
  }
  if (ratio >= 0.85) {
    return "end";
  }
  return "center";
}

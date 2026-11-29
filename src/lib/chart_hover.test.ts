import { describe, expect, test } from "bun:test";
import { nearestIndex, tooltipAlign, tooltipPercent } from "./chart_hover";

describe("chart hover", () => {
  test("snaps to the nearest point and clamps at the edges", () => {
    expect(nearestIndex(-0.5, 12)).toBe(0);
    expect(nearestIndex(0, 12)).toBe(0);
    expect(nearestIndex(0.5, 12)).toBe(6);
    expect(nearestIndex(1, 12)).toBe(11);
    expect(nearestIndex(1.5, 12)).toBe(11);
    expect(nearestIndex(0.4, 1)).toBe(0);
  });

  test("keeps the tooltip inside the card", () => {
    expect(tooltipPercent(0, 12)).toBe(10);
    expect(tooltipPercent(11, 12)).toBe(90);
    expect(tooltipPercent(6, 12)).toBeCloseTo(54.5, 1);
  });

  test("centers the tooltip for a single point", () => {
    expect(tooltipPercent(0, 1)).toBe(50);
  });

  test("flips the tooltip anchor near the edges", () => {
    expect(tooltipAlign(0, 12)).toBe("start");
    expect(tooltipAlign(1, 12)).toBe("start");
    expect(tooltipAlign(2, 12)).toBe("center");
    expect(tooltipAlign(6, 12)).toBe("center");
    expect(tooltipAlign(11, 12)).toBe("end");
    expect(tooltipAlign(0, 1)).toBe("center");
  });
});

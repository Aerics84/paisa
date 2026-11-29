import { describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import { buildInsights, calmState, type InsightInput } from "./dashboard_insights";

const month = (
  m: string,
  income: number,
  expense: number,
  groups: Record<string, number> = {}
) => ({
  month: m,
  income,
  expense,
  groups,
  available: true
});

const baseInput: InsightInput = {
  month: "2022-03",
  isCurrentMonth: true,
  comparisons: [
    month("2021-12", 2000, 500),
    month("2022-01", 2000, 500),
    month("2022-02", 2000, 500),
    month("2022-03", 2000, 500)
  ],
  sequences: [],
  networthPoints: [],
  now: dayjs("2022-03-20")
};

describe("insight baseline", () => {
  test("fires an expense shift only with at least three comparable months", () => {
    const twoMonths = buildInsights({
      ...baseInput,
      comparisons: [month("2022-01", 2000, 500), month("2022-02", 2000, 900)]
    });
    expect(twoMonths.some((insight) => insight.rule === "expense-shift")).toBe(false);

    const fourMonths = buildInsights({
      ...baseInput,
      comparisons: [
        month("2021-12", 2000, 500),
        month("2022-01", 2000, 500),
        month("2022-02", 2000, 500),
        month("2022-03", 2000, 1000)
      ]
    });
    const shift = fourMonths.find((insight) => insight.rule === "expense-shift")!;
    expect(shift.direction).toBe("up");
    expect(shift.baseline).toBeCloseTo(500, 2);
    expect(shift.score).toBeCloseTo(4, 1);
  });

  test("ignores months without data when averaging", () => {
    const result = buildInsights({
      ...baseInput,
      comparisons: [
        month("2021-12", 2000, 500),
        { month: "2022-01", income: 0, expense: 0, groups: {}, available: false },
        month("2022-02", 2000, 500),
        month("2022-03", 2000, 500)
      ]
    });

    expect(result.some((insight) => insight.rule === "expense-shift")).toBe(false);
  });
});

describe("insight ranking", () => {
  test("never returns more than three insights and sorts by score", () => {
    const noisy = buildInsights({
      ...baseInput,
      comparisons: [
        month("2021-12", 1000, 100, { Food: 100 }),
        month("2022-01", 2000, 500, { Food: 500 }),
        month("2022-02", 3000, 500, { Food: 500 }),
        month("2022-03", 9000, 4000, { Food: 3000 })
      ]
    });

    expect(noisy).toHaveLength(3);
    expect(noisy[0].score).toBeGreaterThanOrEqual(noisy[1].score);
    expect(noisy[1].score).toBeGreaterThanOrEqual(noisy[2].score);
  });

  test("reports nothing for a month inside the usual range", () => {
    expect(buildInsights(baseInput)).toEqual([]);
  });
});

describe("calm state", () => {
  test("says nothing reassuring about metrics without data", () => {
    expect(calmState({ hasIncome: true, hasExpenses: true })).toBe("all-clear");
    expect(calmState({ hasIncome: false, hasExpenses: true })).toBe("missing-income");
    expect(calmState({ hasIncome: true, hasExpenses: false })).toBe("missing-expenses");
    expect(calmState({ hasIncome: false, hasExpenses: false })).toBe("missing-both");
  });
});

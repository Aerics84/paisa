import { describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import {
  buildInsights,
  calmState,
  comparisonCoverage,
  type InsightInput
} from "./dashboard_insights";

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
  hasIncome: true,
  hasExpenses: true,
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

describe("missing postings", () => {
  test("does not report expenses or savings when expenses were not booked", () => {
    const result = buildInsights({
      ...baseInput,
      hasExpenses: false,
      comparisons: [
        month("2021-12", 2000, 500),
        month("2022-01", 2000, 500),
        month("2022-02", 2000, 500),
        month("2022-03", 2000, 0)
      ]
    });

    expect(result.some((insight) => insight.rule === "expense-shift")).toBe(false);
    expect(result.some((insight) => insight.rule === "savings-rate")).toBe(false);
    expect(result.some((insight) => insight.rule === "group-spike")).toBe(false);
  });

  test("does not report income when income was not booked", () => {
    const result = buildInsights({
      ...baseInput,
      hasIncome: false,
      comparisons: [
        month("2021-12", 2000, 500),
        month("2022-01", 2000, 500),
        month("2022-02", 2000, 500),
        month("2022-03", 0, 500)
      ]
    });

    expect(result.some((insight) => insight.rule === "income-shift")).toBe(false);
    expect(result.some((insight) => insight.rule === "savings-rate")).toBe(false);
  });

  test("still reports the expense side when only income is missing", () => {
    const result = buildInsights({
      ...baseInput,
      hasIncome: false,
      comparisons: [
        month("2021-12", 2000, 500),
        month("2022-01", 2000, 500),
        month("2022-02", 2000, 500),
        month("2022-03", 0, 1500)
      ]
    });

    expect(result.some((insight) => insight.rule === "expense-shift")).toBe(true);
  });
});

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

describe("structure insights", () => {
  test("reports a group well above its own average", () => {
    const result = buildInsights({
      ...baseInput,
      comparisons: [
        month("2021-12", 2000, 500, { Clothing: 40 }),
        month("2022-01", 2000, 500, { Clothing: 45 }),
        month("2022-02", 2000, 500, { Clothing: 35 }),
        month("2022-03", 2000, 2000, { Clothing: 1200, Food: 300 })
      ]
    });

    const spike = result.find((insight) => insight.rule === "group-spike")!;
    expect(spike.label).toBe("Clothing");
    expect(spike.baseline).toBeCloseTo(40, 2);
    expect(spike.weight).toBeCloseTo(1200, 2);
  });

  test("a group spike needs three prior months that actually had the group", () => {
    const result = buildInsights({
      ...baseInput,
      comparisons: [
        month("2021-12", 2000, 500, { Food: 300 }),
        month("2022-01", 2000, 500, { Food: 300 }),
        month("2022-02", 2000, 500, { Clothing: 0 }),
        month("2022-03", 2000, 1500, { Clothing: 1200, Food: 300 })
      ]
    });

    expect(
      result.some((insight) => insight.rule === "group-spike" && insight.label === "Clothing")
    ).toBe(false);
  });

  test("reports a budget overshoot with its percentage", () => {
    const result = buildInsights({
      ...baseInput,
      budget: {
        accounts: [{ account: "Expenses:Food:Groceries", forecast: 300, actual: 360 }]
      } as any
    });

    const budget = result.find((insight) => insight.rule === "budget-overshoot")!;
    expect(budget.label).toBe("Groceries");
    expect(budget.ratio).toBeCloseTo(1.2, 2);
    expect(budget.score).toBeCloseTo(1.2, 2);
  });
});

describe("time based insights", () => {
  test("reports an overdue recurring payment only in the current month", () => {
    const sequences: any = [
      {
        key: "netflix",
        period: "monthly",
        interval: 1,
        transactions: [],
        pastSchedules: [
          {
            key: "netflix",
            amount: 15,
            scheduled: dayjs("2022-03-15"),
            actual: null,
            transaction: null
          }
        ],
        futureSchedules: []
      }
    ];

    const current = buildInsights({
      ...baseInput,
      isCurrentMonth: true,
      sequences,
      now: dayjs("2022-03-20")
    });
    const past = buildInsights({
      ...baseInput,
      isCurrentMonth: false,
      sequences,
      now: dayjs("2022-03-20")
    });

    expect(current.some((insight) => insight.rule === "recurring-overdue")).toBe(true);
    expect(past.some((insight) => insight.rule === "recurring-overdue")).toBe(false);
    expect(current.find((insight) => insight.rule === "recurring-overdue")!.date).toBe(
      "2022-03-15"
    );
  });

  test("reports a net worth jump only above twice the usual monthly move", () => {
    const points = [
      { date: dayjs("2022-01-31"), value: 100000 },
      { date: dayjs("2022-02-28"), value: 101000 },
      { date: dayjs("2022-03-31"), value: 102000 },
      { date: dayjs("2022-04-30"), value: 103000 },
      { date: dayjs("2022-05-31"), value: 104000 },
      { date: dayjs("2022-06-30"), value: 105000 },
      { date: dayjs("2022-07-31"), value: 106000 },
      { date: dayjs("2022-08-31"), value: 112000 }
    ];

    const result = buildInsights({
      ...baseInput,
      isCurrentMonth: true,
      networthPoints: points
    });

    const jump = result.find((insight) => insight.rule === "networth-jump")!;
    expect(jump.direction).toBe("up");
    expect(jump.amount).toBeCloseTo(6000, 2);
  });
});

describe("calm state", () => {
  const covered = {
    hasIncome: true,
    hasExpenses: true,
    incomeComparable: true,
    expenseComparable: true,
    savingsComparable: true
  };

  test("says nothing reassuring about metrics without data", () => {
    expect(calmState(covered)).toBe("all-clear");
    expect(calmState({ ...covered, hasIncome: false })).toBe("missing-income");
    expect(calmState({ ...covered, hasExpenses: false })).toBe("missing-expenses");
    expect(calmState({ ...covered, hasIncome: false, hasExpenses: false })).toBe("missing-both");
  });

  test("does not claim a usual range without enough comparison months", () => {
    expect(calmState({ ...covered, incomeComparable: false })).toBe("insufficient-history");
    expect(calmState({ ...covered, expenseComparable: false })).toBe("insufficient-history");
    expect(calmState({ ...covered, savingsComparable: false })).toBe("insufficient-history");
  });

  test("counts comparison months per metric", () => {
    const comparisons = [
      month("2021-12", 2000, 0),
      month("2022-01", 2000, 0),
      month("2022-02", 2000, 500),
      month("2022-03", 2000, 500)
    ];

    expect(comparisonCoverage(comparisons)).toEqual({
      income: true,
      expenses: false,
      savingsRate: true
    });
  });
});

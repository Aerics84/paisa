import { describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import { networthComposition, networthDeltas, totalLiabilities } from "./networth_summary";

const day = (value: string) => dayjs(value);

const timeline = [
  { date: day("2025-06-30"), value: 90000 },
  { date: day("2025-12-31"), value: 100000 },
  { date: day("2026-01-31"), value: 110000 },
  { date: day("2026-10-31"), value: 140000 },
  { date: day("2026-11-28"), value: 150000 }
];

describe("total liabilities", () => {
  test("uses the liability root row instead of summing every tree level", () => {
    expect(
      totalLiabilities({
        Liabilities: { balance_amount: 1200 },
        "Liabilities:CreditCard": { balance_amount: 400 },
        "Liabilities:CreditCard:Visa": { balance_amount: 400 },
        "Liabilities:Loan": { balance_amount: 800 }
      })
    ).toBe(1200);
  });

  test("falls back to leaf rows when the root row is missing", () => {
    expect(
      totalLiabilities({
        "Loans:Car": { balance_amount: 800 },
        "Loans:Card": { balance_amount: 400 }
      })
    ).toBe(1200);
  });

  test("reports no liabilities for an empty tree", () => {
    expect(totalLiabilities({})).toBe(0);
  });
});

describe("net worth composition", () => {
  test("splits net worth into investments, checking and liabilities", () => {
    const result = networthComposition({
      networth: 229778.97,
      checking: 10451.29,
      liabilities: 12870
    });

    expect(result.grossAssets).toBeCloseTo(242648.97, 2);
    expect(result.slices.map((slice) => slice.key)).toEqual([
      "investments",
      "checking",
      "liabilities"
    ]);
    expect(result.slices[0].value).toBeCloseTo(232197.68, 2);
    expect(result.slices[1].value).toBeCloseTo(10451.29, 2);
    expect(result.slices[2].value).toBeCloseTo(-12870, 2);
    expect(result.slices[0].barShare).toBeCloseTo(232197.68 / 242648.97, 6);
    expect(result.slices.reduce((sum, slice) => sum + slice.barShare, 0)).toBeCloseTo(1, 6);
  });

  test("omits shares when net worth is not positive", () => {
    const result = networthComposition({ networth: 0, checking: 100, liabilities: 500 });

    expect(result.slices.every((slice) => slice.share === null)).toBe(true);
  });

  test("keeps the bar empty when there are no gross assets", () => {
    const result = networthComposition({ networth: -500, checking: 0, liabilities: 500 });

    expect(result.grossAssets).toBe(0);
    expect(result.slices.every((slice) => slice.barShare === 0)).toBe(true);
  });
});

describe("net worth deltas", () => {
  test("computes month, year-to-date and twelve-month deltas from daily points", () => {
    const deltas = networthDeltas(timeline, day("2026-11-29"));

    expect(deltas.map((delta) => delta.key)).toEqual(["month", "year", "twelveMonths"]);
    expect(deltas[0].delta).toBeCloseTo(10000, 2);
    expect(deltas[0].percent).toBeCloseTo(10000 / 140000, 6);
    expect(deltas[1].delta).toBeCloseTo(50000, 2);
    expect(deltas[2].delta).toBeCloseTo(60000, 2);
  });

  test("drops every row without a baseline", () => {
    expect(networthDeltas([{ date: day("2026-11-28"), value: 100 }], day("2026-11-29"))).toEqual(
      []
    );
  });

  test("omits the percent for a non-positive baseline", () => {
    const deltas = networthDeltas(
      [
        { date: day("2025-12-31"), value: -500 },
        { date: day("2026-11-28"), value: 100 }
      ],
      day("2026-11-29")
    );

    expect(deltas.find((delta) => delta.key === "year")!.percent).toBeNull();
  });
});

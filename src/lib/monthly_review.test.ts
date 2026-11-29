import { describe, expect, test } from "bun:test";
import {
  displayedTrend,
  formatMonthLabel,
  hasRecordedActivity,
  isCurrentMonthlyReview,
  monthlyReviewEndpoint,
  performanceRows,
  positionName,
  shouldApplyMonthlyReview,
  surplusState,
  trendSeries,
  type MonthlyReviewResponse
} from "./monthly_review";

function monthlyReview(overrides: Partial<MonthlyReviewResponse> = {}): MonthlyReviewResponse {
  return {
    month: "2022-02",
    activity_state: "ready",
    period_complete: true,
    net_income_after_tax: 2000,
    net_tax: 100,
    net_expense: 500,
    surplus: 1500,
    has_income_postings: true,
    has_expense_postings: true,
    flow_graph: { nodes: [], links: [] },
    net_income_trend: [
      { month: "2021-12", value: 0, available: false, is_month_to_date: false },
      { month: "2022-01", value: 1800, available: true, is_month_to_date: false },
      { month: "2022-02", value: 2000, available: true, is_month_to_date: false }
    ],
    comparison_trend: [],
    investment_contributions: 300,
    investment_market_movement: 120,
    dividend_income: 20,
    best_performers: [],
    weakest_performers: [],
    performance_state: "not_available",
    performance_as_of: "",
    ...overrides
  };
}

describe("monthly review selection", () => {
  test("accepts the review for the selected month", () => {
    expect(isCurrentMonthlyReview(monthlyReview(), "2022-02")).toBe(true);
  });

  test("rejects a stale review for another month", () => {
    expect(isCurrentMonthlyReview(monthlyReview(), "2022-03")).toBe(false);
  });

  test("rejects a missing review", () => {
    expect(isCurrentMonthlyReview(null, "2022-02")).toBe(false);
  });

  test("builds an encoded endpoint for the selected month", () => {
    expect(monthlyReviewEndpoint("2022-02")).toBe("/api/dashboard/monthly?month=2022-02");
  });
});

describe("monthly review trend", () => {
  test("formats month keys and full timestamps identically", () => {
    expect(formatMonthLabel("2022-01")).toBe("Jan 22");
    expect(formatMonthLabel("2022-01-01T00:00:00Z")).toBe("Jan 22");
  });

  test("keeps missing trend months unavailable instead of zero", () => {
    const series = trendSeries(monthlyReview());

    expect(series[0].value).toBeNull();
    expect(series[0].available).toBe(false);
    expect(series[1].value).toBe(1800);
    expect(series[2].value).toBe(2000);
  });

  test("marks the running month as month-to-date", () => {
    const review = monthlyReview({
      net_income_trend: [
        { month: "2021-12", value: 0, available: false, is_month_to_date: false },
        { month: "2022-01", value: 1800, available: true, is_month_to_date: false },
        { month: "2022-02", value: 500, available: true, is_month_to_date: true }
      ]
    });

    expect(trendSeries(review)[2].isMonthToDate).toBe(true);
  });

  test("returns an empty series when no review is loaded", () => {
    expect(trendSeries(null)).toEqual([]);
  });

  test("first displayed month compares against the hidden month before it", () => {
    const review = monthlyReview({
      net_income_trend: [
        { month: "2022-01", value: 1200, available: true, is_month_to_date: false },
        { month: "2022-02", value: 1500, available: true, is_month_to_date: false },
        { month: "2022-03", value: 1800, available: true, is_month_to_date: false },
        { month: "2022-04", value: 2100, available: true, is_month_to_date: false }
      ]
    });

    const shown = displayedTrend(review);
    expect(shown.map((point) => point.month)).toEqual(["2022-02", "2022-03", "2022-04"]);
    expect(shown[0].baseline).toBe(1200);
    expect(shown[1].baseline).toBe(1500);
    expect(shown[2].baseline).toBe(1800);
  });

  test("baseline stays null when the hidden month has no data", () => {
    const review = monthlyReview({
      net_income_trend: [
        { month: "2022-01", value: 0, available: false, is_month_to_date: false },
        { month: "2022-02", value: 1500, available: true, is_month_to_date: false },
        { month: "2022-03", value: 1800, available: true, is_month_to_date: false },
        { month: "2022-04", value: 2100, available: true, is_month_to_date: false }
      ]
    });

    expect(displayedTrend(review)[0].baseline).toBeNull();
  });
});

describe("position names", () => {
  test("appends the configured display name to the account leaf", () => {
    const previous = (globalThis as any).USER_CONFIG;
    (globalThis as any).USER_CONFIG = {
      commodities: [{ name: "IE00BF0L3536", display_name: "AIB Group" }]
    };

    try {
      expect(positionName("Assets:Equity:IE00BF0L3536")).toEqual({
        label: "IE00BF0L3536",
        displayName: "AIB Group"
      });
      expect(positionName("Assets:Equity:ETH")).toEqual({ label: "ETH", displayName: "" });
    } finally {
      (globalThis as any).USER_CONFIG = previous;
    }
  });
});

describe("monthly review states", () => {
  test("reports a month without postings as no recorded activity", () => {
    const review = monthlyReview({
      activity_state: "no_recorded_activity",
      has_income_postings: false,
      has_expense_postings: false,
      net_income_after_tax: 0,
      net_expense: 0,
      surplus: 0
    });

    expect(hasRecordedActivity(review)).toBe(false);
    expect(surplusState(review)).toBe("no-activity");
  });

  test("does not claim a surplus when income is missing", () => {
    const review = monthlyReview({
      has_income_postings: false,
      net_income_after_tax: 0,
      surplus: -500
    });

    expect(surplusState(review)).toBe("income-missing");
  });

  test("does not claim a surplus when expenses are missing", () => {
    const review = monthlyReview({ has_expense_postings: false, net_expense: 0, surplus: 2000 });

    expect(surplusState(review)).toBe("expense-missing");
  });

  test("reports a real deficit as ready", () => {
    const review = monthlyReview({ net_income_after_tax: 900, net_expense: 1000, surplus: -100 });

    expect(surplusState(review)).toBe("ready");
  });

  test("never turns missing performance into zero-return rows", () => {
    const rows = performanceRows(monthlyReview());

    expect(rows.best).toEqual([]);
    expect(rows.weakest).toEqual([]);
    expect(rows.asOf).toBeNull();
  });

  test("keeps the separately identified dividend amount", () => {
    const rows = performanceRows(
      monthlyReview({
        performance_state: "ready",
        performance_as_of: "2022-02-28T00:00:00Z",
        best_performers: [
          {
            account: "Assets:Equity:VWCE",
            gain_loss: 100,
            total_return_percent: 10,
            dividend_income: 20,
            net_contributions: 0,
            net_withdrawals: 0,
            price_as_of: "2022-02-28T00:00:00Z"
          }
        ]
      })
    );

    expect(rows.best[0].dividend_income).toBe(20);
    expect(rows.asOf).toBe("2022-02-28T00:00:00Z");
  });
});

describe("monthly review response application", () => {
  test("accepts only the latest matching response", () => {
    expect(shouldApplyMonthlyReview(monthlyReview(), "2022-02", 2, 2)).toBe(true);
    expect(shouldApplyMonthlyReview(monthlyReview(), "2022-02", 1, 2)).toBe(false);
    expect(shouldApplyMonthlyReview(monthlyReview(), "2022-03", 2, 2)).toBe(false);
    expect(shouldApplyMonthlyReview(null, "2022-02", 2, 2)).toBe(false);
  });
});

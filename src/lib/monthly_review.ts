import dayjs from "dayjs";
import { findCommodityInfo } from "./commodity";
import type { Graph } from "./utils";

export type MonthlyActivityState = "ready" | "no_recorded_activity";
export type MonthlyPerformanceState = "ready" | "not_available";

export interface MonthlyMetricPoint {
  month: string;
  value: number;
  available: boolean;
  is_month_to_date: boolean;
}

/**
 * One month of the series the insight rules compare. Every month is cut off at
 * the same day of month as the selected month, so a running month is never
 * compared against complete months.
 */
export interface MonthlyComparison {
  month: string;
  income: number;
  expense: number;
  groups: Record<string, number>;
  available: boolean;
}

export interface MonthlyPositionPerformance {
  account: string;
  gain_loss: number;
  total_return_percent: number;
  dividend_income: number;
  net_contributions: number;
  net_withdrawals: number;
  price_as_of: string;
}

/**
 * Period-specific review response. Live net worth and checking balances are
 * intentionally not part of it.
 */
export interface MonthlyReviewResponse {
  month: string;
  activity_state: MonthlyActivityState;
  period_complete: boolean;
  net_income_after_tax: number;
  net_tax: number;
  net_expense: number;
  surplus: number;
  has_income_postings: boolean;
  has_expense_postings: boolean;
  flow_graph: Graph;
  net_income_trend: MonthlyMetricPoint[];
  comparison_trend: MonthlyComparison[];
  investment_contributions: number;
  investment_market_movement: number;
  dividend_income: number;
  best_performers: MonthlyPositionPerformance[];
  weakest_performers: MonthlyPositionPerformance[];
  performance_state: MonthlyPerformanceState;
  performance_as_of: string;
}

/**
 * A response is only renderable while it still belongs to the selected month.
 * This prevents an older asynchronous request from overwriting a newer pick.
 */
export function isCurrentMonthlyReview(
  review: MonthlyReviewResponse | null,
  selectedMonth: string
): boolean {
  return !!review && !!selectedMonth && review.month === selectedMonth;
}

export function monthlyReviewEndpoint(selectedMonth: string): string {
  return `/api/dashboard/monthly?month=${encodeURIComponent(selectedMonth)}`;
}

export function shouldApplyMonthlyReview(
  review: MonthlyReviewResponse | null,
  selectedMonth: string,
  request: number,
  latestRequest: number
): boolean {
  return request === latestRequest && isCurrentMonthlyReview(review, selectedMonth);
}

export interface TrendPoint {
  month: string;
  value: number | null;
  available: boolean;
  isMonthToDate: boolean;
}

/**
 * Missing months stay `null`; they must never be plotted or labelled as 0.
 */
export function trendSeries(review: MonthlyReviewResponse | null): TrendPoint[] {
  if (!review?.net_income_trend) {
    return [];
  }

  return review.net_income_trend.map((point) => ({
    month: point.month,
    value: point.available ? point.value : null,
    available: point.available,
    isMonthToDate: point.is_month_to_date
  }));
}

export interface DisplayedTrendPoint extends TrendPoint {
  /**
   * Value of the month immediately before this one in the full series. The
   * server sends more months than the UI shows, so the oldest visible month
   * still has a comparison.
   */
  baseline: number | null;
}

/**
 * The last `count` trend points, each carrying its own baseline. Missing
 * months stay null; a hidden month without data yields no baseline.
 */
export function displayedTrend(
  review: MonthlyReviewResponse | null,
  count = 3
): DisplayedTrendPoint[] {
  const series = trendSeries(review);
  if (series.length === 0) {
    return [];
  }

  const start = Math.max(0, series.length - count);

  return series.slice(start).map((point, index) => {
    const previous = series[start + index - 1];
    return {
      ...point,
      baseline: previous && previous.available ? previous.value : null
    };
  });
}

export function hasRecordedActivity(review: MonthlyReviewResponse | null): boolean {
  return review?.activity_state === "ready";
}

export type SurplusState =
  "ready" | "no-activity" | "income-missing" | "expense-missing" | "no-income-or-expense";

/**
 * A surplus is only shown when the month has both recorded income and recorded
 * expenses. Otherwise the interface shows the missing side instead of turning
 * incomplete bookkeeping into a confident number.
 */
export function surplusState(review: MonthlyReviewResponse | null): SurplusState {
  if (!review || review.activity_state !== "ready") {
    return "no-activity";
  }

  if (!review.has_income_postings && review.has_expense_postings) {
    return "income-missing";
  }

  if (review.has_income_postings && !review.has_expense_postings) {
    return "expense-missing";
  }

  if (!review.has_income_postings && !review.has_expense_postings) {
    return "no-income-or-expense";
  }

  return "ready";
}

export interface PerformanceRows {
  best: MonthlyPositionPerformance[];
  weakest: MonthlyPositionPerformance[];
  asOf: string | null;
}

/**
 * Ranking rows are only returned for a ready state; a not-available state is
 * never converted into a list of zero-return positions.
 */
export function performanceRows(review: MonthlyReviewResponse | null): PerformanceRows {
  if (!review || review.performance_state !== "ready") {
    return { best: [], weakest: [], asOf: null };
  }

  return {
    best: review.best_performers ?? [],
    weakest: review.weakest_performers ?? [],
    asOf: review.performance_as_of || null
  };
}

export function positionLabel(account: string): string {
  const parts = account.split(":");
  return parts[parts.length - 1] || account;
}

/**
 * The account leaf plus the commodity display name configured for it, if any.
 * Accounts without a configured display name keep an empty string so callers
 * never render an empty pair of brackets.
 */
export function positionName(account: string): { label: string; displayName: string } {
  const label = positionLabel(account);
  return { label, displayName: findCommodityInfo(label).displayName };
}

/**
 * Formats both a `YYYY-MM` key and a full RFC3339 timestamp as a compact
 * month label. Checking history is serialized as a timestamp, while trend
 * points are serialized as month keys.
 */
export function formatMonthLabel(value: string): string {
  // Checking-history months arrive as RFC3339 timestamps. Parsing the instant
  // shifts the month for browsers west of the server offset, so keep the
  // calendar bucket from the wire string.
  const month = value.length >= 7 ? value.slice(0, 7) : value;
  const date = month.length === 7 ? dayjs(month + "-01") : dayjs(month);
  return date.isValid() ? date.format("MMM YY") : value;
}

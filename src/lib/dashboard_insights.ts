import type { Dayjs } from "dayjs";
import type { MonthlyComparison } from "./monthly_review";
import type { Budget, TransactionSequence } from "./utils";

export type InsightRule =
  | "group-spike"
  | "expense-shift"
  | "income-shift"
  | "savings-rate"
  | "budget-overshoot"
  | "recurring-overdue"
  | "networth-jump";

export type InsightTone = "positive" | "warning" | "negative";

export interface InsightCandidate {
  rule: InsightRule;
  tone: InsightTone;
  /** Deviation divided by its threshold, so a firing rule always scores >= 1. */
  score: number;
  /** Absolute amount in the ledger currency, used as the tie-break. */
  weight: number;
  /** Group or account name, when the rule reports one. */
  label?: string;
  /** Currency amount, or a ratio for the savings rate rule. */
  amount?: number;
  /** Comparison value in the same unit as `amount`. */
  baseline?: number;
  /** Actual-to-baseline ratio for the budget rule. */
  ratio?: number;
  /** Number of affected accounts for the budget rule. */
  count?: number;
  direction?: "up" | "down";
}

export interface InsightInput {
  month: string;
  isCurrentMonth: boolean;
  /** Seven months, the selected one last, all cut off at the same day. */
  comparisons: MonthlyComparison[];
  budget?: Budget;
  /** Enriched sequences (`enrichTrantionSequence`). */
  sequences: TransactionSequence[];
  networthPoints: Array<{ date: Dayjs; value: number }>;
  now: Dayjs;
}

export type CalmState = "all-clear" | "missing-income" | "missing-expenses" | "missing-both";

const MIN_BASELINE_MONTHS = 3;
const MAX_INSIGHTS = 3;
const RULE_ORDER: InsightRule[] = [
  "group-spike",
  "expense-shift",
  "income-shift",
  "savings-rate",
  "budget-overshoot",
  "recurring-overdue",
  "networth-jump"
];

/**
 * What the quiet state may claim. "All clear" is only allowed when both sides
 * of the surplus actually have postings.
 */
export function calmState(input: { hasIncome: boolean; hasExpenses: boolean }): CalmState {
  if (input.hasIncome && input.hasExpenses) {
    return "all-clear";
  }
  if (!input.hasIncome && !input.hasExpenses) {
    return "missing-both";
  }
  return input.hasIncome ? "missing-expenses" : "missing-income";
}

function mean(values: number[]): number {
  return values.reduce((sum, value) => sum + value, 0) / values.length;
}

interface Deviation {
  score: number;
  direction: "up" | "down";
}

/**
 * A rule fires only when the absolute difference clears `floor` and the
 * relative difference clears `threshold`. A zero baseline never fires: there
 * is nothing to compare against.
 */
function deviation(
  value: number,
  baseline: number,
  threshold: number,
  floor: number
): Deviation | null {
  const diff = value - baseline;
  if (Math.abs(diff) < floor || baseline === 0) {
    return null;
  }

  const ratio = Math.abs(diff) / Math.abs(baseline);
  if (ratio < threshold) {
    return null;
  }

  return { score: ratio / threshold, direction: diff >= 0 ? "up" : "down" };
}

function comparableMonths(comparisons: MonthlyComparison[]): {
  current: MonthlyComparison;
  prior: MonthlyComparison[];
} | null {
  if (comparisons.length < 2) {
    return null;
  }

  const current = comparisons[comparisons.length - 1];
  const prior = comparisons.slice(0, -1).filter((point) => point.available);
  if (prior.length < MIN_BASELINE_MONTHS) {
    return null;
  }

  return { current, prior };
}

function incomeShift(input: InsightInput, prior: MonthlyComparison[], current: MonthlyComparison) {
  const baseline = mean(prior.map((point) => point.income));
  const result = deviation(current.income, baseline, 0.25, 50);
  if (!result) {
    return [];
  }

  return [
    {
      rule: "income-shift" as const,
      tone: result.direction === "up" ? ("positive" as const) : ("warning" as const),
      score: result.score,
      weight: Math.abs(current.income - baseline),
      amount: current.income,
      baseline,
      direction: result.direction
    }
  ];
}

function expenseShift(input: InsightInput, prior: MonthlyComparison[], current: MonthlyComparison) {
  const baseline = mean(prior.map((point) => point.expense));
  const result = deviation(current.expense, baseline, 0.25, 50);
  if (!result) {
    return [];
  }

  const tone =
    result.direction === "down"
      ? ("positive" as const)
      : result.score >= 3
        ? ("negative" as const)
        : ("warning" as const);

  return [
    {
      rule: "expense-shift" as const,
      tone,
      score: result.score,
      weight: Math.abs(current.expense - baseline),
      amount: current.expense,
      baseline,
      direction: result.direction
    }
  ];
}

function savingsRate(input: InsightInput, prior: MonthlyComparison[], current: MonthlyComparison) {
  if (current.income <= 0) {
    return [];
  }

  const rates = prior
    .filter((point) => point.income > 0)
    .map((point) => (point.income - point.expense) / point.income);
  if (rates.length < MIN_BASELINE_MONTHS) {
    return [];
  }

  const baselineRate = mean(rates);
  const currentRate = (current.income - current.expense) / current.income;
  const diff = currentRate - baselineRate;
  if (Math.abs(diff) < 0.1) {
    return [];
  }

  return [
    {
      rule: "savings-rate" as const,
      tone: diff >= 0 ? ("positive" as const) : ("warning" as const),
      score: Math.abs(diff) / 0.1,
      weight: Math.abs(diff * current.income),
      amount: currentRate,
      baseline: baselineRate,
      direction: diff >= 0 ? ("up" as const) : ("down" as const)
    }
  ];
}

// Filled in by the following task: group, budget, recurring and net worth.
function groupSpike(
  input: InsightInput,
  prior: MonthlyComparison[],
  current: MonthlyComparison
): InsightCandidate[] {
  return [];
}

function budgetOvershoot(input: InsightInput): InsightCandidate[] {
  return [];
}

function recurringOverdue(input: InsightInput): InsightCandidate[] {
  return [];
}

function networthJump(input: InsightInput): InsightCandidate[] {
  return [];
}

export function buildInsights(input: InsightInput): InsightCandidate[] {
  const comparable = comparableMonths(input.comparisons);
  const candidates: InsightCandidate[] = [];

  if (comparable) {
    const { current, prior } = comparable;
    candidates.push(
      ...groupSpike(input, prior, current),
      ...expenseShift(input, prior, current),
      ...incomeShift(input, prior, current),
      ...savingsRate(input, prior, current)
    );
  }

  candidates.push(...budgetOvershoot(input), ...recurringOverdue(input), ...networthJump(input));

  return candidates
    .sort(
      (a, b) =>
        b.score - a.score ||
        b.weight - a.weight ||
        RULE_ORDER.indexOf(a.rule) - RULE_ORDER.indexOf(b.rule)
    )
    .slice(0, MAX_INSIGHTS);
}

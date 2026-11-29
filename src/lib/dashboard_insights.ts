import type { Dayjs } from "dayjs";
import type { MonthlyComparison } from "./monthly_review";
import { nextUnpaidSchedule } from "./transaction_sequence";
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
  /**
   * Deviation divided by its threshold. Comparison rules score >= 1 when they
   * fire; the budget rule also emits a near-limit candidate below 1.
   */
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
  /** ISO date of the missed schedule, for the recurring rule. */
  date?: string;
  direction?: "up" | "down";
}

export interface InsightInput {
  month: string;
  isCurrentMonth: boolean;
  /** Whether the selected month has income postings at all. */
  hasIncome: boolean;
  /** Whether the selected month has non-tax expense postings at all. */
  hasExpenses: boolean;
  /** Seven months, the selected one last, all cut off at the same day. */
  comparisons: MonthlyComparison[];
  budget?: Budget;
  /** Enriched sequences (`enrichTrantionSequence`). */
  sequences: TransactionSequence[];
  networthPoints: Array<{ date: Dayjs; value: number }>;
  now: Dayjs;
}

export type CalmState =
  "all-clear" | "insufficient-history" | "missing-income" | "missing-expenses" | "missing-both";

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
 * What the quiet state may claim. "All clear" needs postings on both sides and
 * a baseline for every compared metric; otherwise the sentence would cover a
 * metric that was never compared.
 */
export function calmState(input: {
  hasIncome: boolean;
  hasExpenses: boolean;
  incomeComparable: boolean;
  expenseComparable: boolean;
  savingsComparable: boolean;
}): CalmState {
  if (!input.hasIncome && !input.hasExpenses) {
    return "missing-both";
  }
  if (!input.hasIncome) {
    return "missing-income";
  }
  if (!input.hasExpenses) {
    return "missing-expenses";
  }
  if (!input.incomeComparable || !input.expenseComparable || !input.savingsComparable) {
    return "insufficient-history";
  }
  return "all-clear";
}

export interface ComparisonCoverage {
  income: boolean;
  expenses: boolean;
  savingsRate: boolean;
}

/**
 * Which metrics have enough comparable history to be judged. The baseline is
 * the months before the selected one; a month only counts when it had a value
 * for that metric.
 */
export function comparisonCoverage(comparisons: MonthlyComparison[]): ComparisonCoverage {
  if (comparisons.length < 2) {
    return { income: false, expenses: false, savingsRate: false };
  }

  const prior = comparisons.slice(0, -1).filter((point) => point.available);
  const withIncome = prior.filter((point) => point.income > 0).length;
  const withExpenses = prior.filter((point) => point.expense > 0).length;

  return {
    income: withIncome >= MIN_BASELINE_MONTHS,
    expenses: withExpenses >= MIN_BASELINE_MONTHS,
    savingsRate: withIncome >= MIN_BASELINE_MONTHS
  };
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
  const candidates: InsightCandidate[] = [];

  for (const [label, value] of Object.entries(current.groups)) {
    if (value < 100) {
      continue;
    }

    const history = prior.map((point) => point.groups[label] ?? 0).filter((amount) => amount > 0);
    if (history.length < MIN_BASELINE_MONTHS) {
      continue;
    }

    const baseline = mean(history);
    const result = deviation(value, baseline, 0.25, 50);
    if (!result || result.direction !== "up") {
      continue;
    }

    candidates.push({
      rule: "group-spike",
      tone: result.score >= 3 ? "negative" : "warning",
      score: result.score,
      weight: value,
      label,
      amount: value,
      baseline,
      direction: "up"
    });
  }

  return candidates;
}

function budgetOvershoot(input: InsightInput): InsightCandidate[] {
  const accounts = input.budget?.accounts ?? [];
  const withForecast = accounts.filter((account) => (account.forecast ?? 0) > 0);

  const overspent = withForecast
    .filter((account) => account.actual > account.forecast)
    .map((account) => ({
      label: account.account.split(":").at(-1) ?? account.account,
      actual: account.actual,
      forecast: account.forecast,
      ratio: account.actual / account.forecast
    }));

  if (overspent.length === 0) {
    const near = withForecast.filter((account) => account.actual / account.forecast >= 0.9);
    if (near.length === 0) {
      return [];
    }

    const closest = near.reduce((worst, account) =>
      account.actual / account.forecast > worst.actual / worst.forecast ? account : worst
    );
    const ratio = closest.actual / closest.forecast;

    return [
      {
        rule: "budget-overshoot",
        tone: "warning",
        score: ratio,
        weight: 0,
        label: closest.account.split(":").at(-1) ?? closest.account,
        amount: closest.actual,
        baseline: closest.forecast,
        ratio,
        count: near.length
      }
    ];
  }

  const worst = overspent.reduce((current, account) =>
    account.ratio > current.ratio ? account : current
  );

  return [
    {
      rule: "budget-overshoot",
      tone: worst.ratio >= 1.2 ? "negative" : "warning",
      score: worst.ratio,
      weight: overspent.reduce((sum, account) => sum + (account.actual - account.forecast), 0),
      label: worst.label,
      amount: worst.actual,
      baseline: worst.forecast,
      ratio: worst.ratio,
      count: overspent.length
    }
  ];
}

function recurringOverdue(input: InsightInput): InsightCandidate[] {
  if (!input.isCurrentMonth) {
    return [];
  }

  const candidates: InsightCandidate[] = [];
  for (const sequence of input.sequences) {
    const schedule = nextUnpaidSchedule(sequence);
    if (!schedule || !schedule.scheduled.isBefore(input.now, "day")) {
      continue;
    }

    candidates.push({
      rule: "recurring-overdue",
      tone: "warning",
      score: 1,
      weight: schedule.amount ?? 0,
      label: schedule.transaction?.postings?.[0]?.payee ?? sequence.key,
      amount: schedule.amount,
      date: schedule.scheduled.format("YYYY-MM-DD"),
      direction: "up"
    });
  }

  return candidates;
}

function networthJump(input: InsightInput): InsightCandidate[] {
  if (!input.isCurrentMonth || input.networthPoints.length < 4) {
    return [];
  }

  const monthly = new Map<string, { date: Dayjs; value: number }>();
  for (const point of [...input.networthPoints].sort(
    (a, b) => a.date.valueOf() - b.date.valueOf()
  )) {
    monthly.set(point.date.format("YYYY-MM"), point);
  }

  const anchors = [...monthly.values()];
  if (anchors.length < 4) {
    return [];
  }

  const deltas = anchors.slice(1).map((point, index) => point.value - anchors[index].value);
  const past = deltas.slice(0, -1).map((delta) => Math.abs(delta));
  if (past.length < MIN_BASELINE_MONTHS) {
    return [];
  }

  const usual = mean(past);
  const delta = deltas[deltas.length - 1];
  if (usual === 0 || Math.abs(delta) < 2 * usual || Math.abs(delta) < 1000) {
    return [];
  }

  return [
    {
      rule: "networth-jump",
      tone: delta >= 0 ? "positive" : "negative",
      score: Math.abs(delta) / (2 * usual),
      weight: Math.abs(delta),
      amount: delta,
      baseline: usual,
      direction: delta >= 0 ? "up" : "down"
    }
  ];
}

export function buildInsights(input: InsightInput): InsightCandidate[] {
  const comparable = comparableMonths(input.comparisons);
  const candidates: InsightCandidate[] = [];

  if (comparable) {
    const { current, prior } = comparable;
    // A side without postings has no value to compare. Its zero is missing
    // data, not a real drop, so the rules for that side stay silent.
    if (input.hasExpenses) {
      candidates.push(...groupSpike(input, prior, current), ...expenseShift(input, prior, current));
    }
    if (input.hasIncome) {
      candidates.push(...incomeShift(input, prior, current));
      if (input.hasExpenses) {
        candidates.push(...savingsRate(input, prior, current));
      }
    }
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

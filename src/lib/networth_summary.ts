import type { Dayjs } from "dayjs";

export type LiabilityLike = { balance_amount: number };

export type CompositionKey = "investments" | "checking" | "liabilities";

export interface CompositionSlice {
  key: CompositionKey;
  /** Liabilities are negative: they reduce the net worth they are shown under. */
  value: number;
  /** Share of the total net worth, null when net worth is not positive. */
  share: number | null;
  /** Share of the bar, which only covers gross assets. */
  barShare: number;
}

export interface NetworthComposition {
  total: number;
  grossAssets: number;
  slices: CompositionSlice[];
}

/**
 * `/api/liabilities/balance` returns a tree: every account level has its own
 * row and a parent row already contains its children. Summing every row would
 * count the same debt several times, so the `Liabilities` root row wins and
 * only leaf rows are summed when it is missing.
 */
export function totalLiabilities(breakdowns: Record<string, LiabilityLike>): number {
  const keys = Object.keys(breakdowns);
  if (keys.length === 0) {
    return 0;
  }

  const root = breakdowns["Liabilities"];
  if (root) {
    return root.balance_amount;
  }

  return keys
    .filter((key) => !keys.some((other) => other !== key && other.startsWith(`${key}:`)))
    .reduce((sum, key) => sum + breakdowns[key].balance_amount, 0);
}

export function networthComposition(input: {
  networth: number;
  checking: number;
  liabilities: number;
}): NetworthComposition {
  const investments = input.networth + input.liabilities - input.checking;
  const grossAssets = investments + input.checking;

  const slice = (key: CompositionKey, value: number, inBar: boolean): CompositionSlice => ({
    key,
    value,
    share: input.networth > 0 ? value / input.networth : null,
    barShare: inBar && grossAssets > 0 && value > 0 ? value / grossAssets : 0
  });

  return {
    total: input.networth,
    grossAssets,
    slices: [
      slice("investments", investments, true),
      slice("checking", input.checking, true),
      slice("liabilities", -input.liabilities, false)
    ]
  };
}

export type NetworthDeltaKey = "month" | "year" | "twelveMonths";

export interface NetworthDelta {
  key: NetworthDeltaKey;
  from: number;
  to: number;
  delta: number;
  /** Null when the baseline is not positive, because a percentage would lie. */
  percent: number | null;
}

export interface NetworthPoint {
  date: Dayjs;
  value: number;
}

function pointAtOrBefore(points: NetworthPoint[], limit: Dayjs): NetworthPoint | null {
  let found: NetworthPoint | null = null;
  for (const point of points) {
    if (!point.date.isAfter(limit, "day")) {
      found = point;
    }
  }
  return found;
}

/**
 * Three changes of the total net worth. Baselines come from the daily timeline
 * so "this month" and "since January" match the calendar, not the chart's
 * monthly sample points. Rows without a baseline are dropped instead of being
 * shown as a change from zero.
 */
export function networthDeltas(points: NetworthPoint[], now: Dayjs): NetworthDelta[] {
  if (points.length < 2) {
    return [];
  }

  const sorted = [...points].sort((a, b) => a.date.valueOf() - b.date.valueOf());
  const current = sorted[sorted.length - 1];

  const targets: Array<{ key: NetworthDeltaKey; limit: Dayjs }> = [
    { key: "month", limit: now.subtract(1, "month").endOf("month") },
    { key: "year", limit: now.startOf("year").subtract(1, "day") },
    { key: "twelveMonths", limit: now.subtract(12, "month") }
  ];

  const deltas: NetworthDelta[] = [];
  for (const target of targets) {
    const baseline = pointAtOrBefore(sorted, target.limit);
    if (!baseline) {
      continue;
    }

    const delta = current.value - baseline.value;
    deltas.push({
      key: target.key,
      from: baseline.value,
      to: current.value,
      delta,
      percent: baseline.value > 0 ? delta / baseline.value : null
    });
  }

  return deltas;
}

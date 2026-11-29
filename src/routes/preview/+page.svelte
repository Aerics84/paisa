<script lang="ts">
  import * as d3 from "d3";
  import dayjs from "dayjs";
  import _ from "lodash";
  import { onMount, untrack } from "svelte";
  import { categoryColor, categoryVisual } from "$lib/colors";
  import { renderFlow } from "$lib/cash_flow";
  import DashboardSectionHeader from "$lib/components/dashboard/DashboardSectionHeader.svelte";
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
    type MonthlyReviewResponse
  } from "$lib/monthly_review";
  import { networthComposition, networthDeltas, totalLiabilities } from "$lib/networth_summary";
  import { nearestIndex, tooltipAlign, tooltipPercent } from "$lib/chart_hover";
  import {
    buildInsights,
    calmState,
    comparisonCoverage,
    type InsightCandidate
  } from "$lib/dashboard_insights";
  import {
    createFlowRenderController,
    flowCanvasHeight,
    flowSignature,
    flowState
  } from "$lib/preview_flow";
  import { getDashboard } from "$lib/api/dashboard";
  import { getLiabilityBalance } from "$lib/api/liabilities";
  import { getNetworth } from "$lib/api/assets";
  import {
    enrichTrantionSequence,
    nextUnpaidSchedule,
    scheduleIcon,
    sortTrantionSequence
  } from "$lib/transaction_sequence";
  import {
    ajax,
    formatCurrencyCrudeWithSymbol,
    formatCurrencyWithSymbol,
    formatFloat,
    formatPercentage,
    type AssetBreakdown,
    type Budget,
    type CashFlow,
    type GoalSummary,
    type LiabilityBreakdown,
    type Networth,
    type TransactionSequence,
    now
  } from "$lib/utils";
  import { dateMax, dateMin, month, refresh } from "../../store";
  import { t } from "$lib/i18n";
  import PreviewDashboardSettings from "$lib/components/PreviewDashboardSettings.svelte";
  import PreviewRecentTransactions from "$lib/components/PreviewRecentTransactions.svelte";
  import {
    latestTransactions,
    loadLayout,
    saveLayout,
    type PreviewDashboardLayout
  } from "$lib/preview_dashboard";
  import type { Transaction } from "$lib/api/ledger";

  // The app is client-only (ssr = false), so a synchronous read avoids a layout flash.
  let dashboardLayout = $state<PreviewDashboardLayout>(loadLayout());
  let showDashboardSettings = $state(false);
  let customizeButtonEl = $state<HTMLButtonElement | null>(null);

  function updateDashboardLayout(next: PreviewDashboardLayout) {
    dashboardLayout = next;
    saveLayout(next);
  }

  type CheckingBalancePoint = {
    month: string;
    account: string;
    balance: number;
  };

  type InsightTone = "positive" | "warning" | "negative" | "neutral";

  type WidgetState = "ready" | "insufficient-data" | "not-configured";

  const heroChartHeight = 190;

  let cashFlows = $state<CashFlow[]>([]);
  let checkingBalances = $state<Record<string, AssetBreakdown>>({});
  let checkingBalanceTimeline = $state<CheckingBalancePoint[]>([]);
  let availableMonthRange = $state<{ from: dayjs.Dayjs; to: dayjs.Dayjs } | null>(null);
  let goalSummaries = $state<GoalSummary[]>([]);
  let transactionSequences = $state<TransactionSequence[]>([]);
  let recurringSequences = $state<TransactionSequence[]>([]);
  let transactions = $state<Transaction[]>([]);
  let budgetsByMonth = $state<Record<string, Budget>>({});
  let liabilityBreakdowns = $state<Record<string, LiabilityBreakdown>>({});
  let networthOverview = $state<Networth>();
  let networthTimeline = $state<Networth[]>([]);
  let monthlyReview = $state<MonthlyReviewResponse | null>(null);
  let monthlyReviewLoading = $state(false);
  let monthlyReviewError = $state(false);
  let monthlyReviewRequest = 0;
  let sankeyEmpty = $state(true);
  let loadError = $state(false);

  const flowRenderer = createFlowRenderController({
    render: (graph) => {
      if (!document.getElementById("d3-expense-flow")) {
        throw new Error("flow canvas missing");
      }
      renderFlow(graph, { withCurrency: true, height: flowChartHeight });
    },
    clear: () => d3.select("#d3-expense-flow").selectAll("*").remove()
  });

  async function initDemo() {
    await ajax("/api/init", {
      method: "POST",
      body: JSON.stringify({
        regional_profile: USER_CONFIG?.regional_profile || "india"
      })
    });
    await refresh();
  }

  async function loadMonthlyReview(selectedMonth: string) {
    const request = ++monthlyReviewRequest;
    monthlyReviewLoading = true;

    try {
      const response = (await ajax(monthlyReviewEndpoint(selectedMonth))) as MonthlyReviewResponse;
      if (!shouldApplyMonthlyReview(response, selectedMonth, request, monthlyReviewRequest)) {
        return;
      }
      monthlyReview = response;
      monthlyReviewError = false;
    } catch {
      if (request === monthlyReviewRequest) {
        monthlyReview = null;
        monthlyReviewError = true;
      }
    } finally {
      if (request === monthlyReviewRequest) {
        monthlyReviewLoading = false;
      }
    }
  }

  function applyAvailableMonthRange(range: { from: dayjs.Dayjs; to: dayjs.Dayjs } | null) {
    if (!range?.from || !range?.to) {
      return;
    }

    const from = dayjs(range.from);
    const to = dayjs(range.to);
    if (
      from.isValid() &&
      to.isValid() &&
      from.year() >= 1900 &&
      to.year() >= 1900 &&
      !to.isBefore(from)
    ) {
      dateMin.set(from);
      dateMax.set(to);
    }
  }

  function renderMonthlyFlow(review: MonthlyReviewResponse) {
    const signature = flowSignature(review);
    const state = flowState(review.flow_graph);
    try {
      // d3.sankey rewrites link endpoints into node references. Work on a
      // snapshot so the review state keeps the wire shape other readers expect.
      flowRenderer.update($state.snapshot(review.flow_graph), signature, state);
    } catch (error) {
      console.error("Failed to render monthly flow", error);
    }
  }

  function flowCanvas(_node: SVGElement, review: MonthlyReviewResponse | null) {
    let current = review;
    let frame = 0;

    const draw = () => {
      frame = 0;
      if (!current) {
        return;
      }
      renderMonthlyFlow(current);
    };

    const schedule = () => {
      if (frame) {
        cancelAnimationFrame(frame);
      }
      frame = requestAnimationFrame(draw);
    };

    schedule();

    return {
      update(next: MonthlyReviewResponse | null) {
        current = next;
        schedule();
      },
      destroy() {
        if (frame) {
          cancelAnimationFrame(frame);
        }
      }
    };
  }

  onMount(async () => {
    try {
      const [dashboard, networthResponse, liabilitiesResponse] = await Promise.all([
        getDashboard(),
        getNetworth(),
        getLiabilityBalance()
      ]);

      cashFlows = dashboard.cashFlows;
      goalSummaries = _.sortBy(dashboard.goalSummaries, (goal) => -goal.priority);
      budgetsByMonth = dashboard.budget.budgetsByMonth;
      recurringSequences = enrichTrantionSequence(dashboard.transactionSequences);
      transactionSequences = _.take(sortTrantionSequence(recurringSequences), 12);
      transactions = latestTransactions(dashboard.transactions || [], 6);
      checkingBalances = dashboard.checkingBalances.asset_breakdowns;
      checkingBalanceTimeline = dashboard.checkingBalanceTimeline || [];
      availableMonthRange = dashboard.availableMonthRange || null;
      applyAvailableMonthRange(availableMonthRange);
      networthOverview = dashboard.networth.networth;
      networthTimeline = networthResponse.networthTimeline;
      liabilityBreakdowns = liabilitiesResponse.liability_breakdowns;
      loadError = false;
    } catch {
      loadError = true;
    }
  });

  function networthValue(point: Networth) {
    return point?.investmentAmount + point?.gainAmount - point?.withdrawalAmount;
  }

  function sampledIndices(length: number, count = 5) {
    if (length <= count) {
      return _.range(length);
    }

    return _.uniq(_.range(count).map((index) => Math.round((index * (length - 1)) / (count - 1))));
  }

  function monthLabels(months: string[], count = 5) {
    if (!months.length) {
      return [];
    }

    return sampledIndices(months.length, count).map((index) => formatMonthLabel(months[index]));
  }

  function valueTicks(min: number, max: number, count = 3, height = heroChartHeight) {
    const spread = max - min || Math.max(Math.abs(max), 1);

    return _.range(count).map((index) => {
      const ratio = count === 1 ? 0 : index / (count - 1);
      const value = max - spread * ratio;

      return {
        label: formatCurrencyCrudeWithSymbol(value, 0),
        top: ratio * 100,
        y: ratio * height
      };
    });
  }

  function valueToY(value: number, min: number, max: number, height: number) {
    const spread = max - min || 1;
    return ((max - value) / spread) * height;
  }

  function hoverIndexFromEvent(event: PointerEvent, count: number): number | null {
    const rect = (event.currentTarget as SVGGraphicsElement).getBoundingClientRect();
    if (rect.width <= 0) {
      return null;
    }
    return nearestIndex((event.clientX - rect.left) / rect.width, count);
  }

  function pathForValues(
    values: Array<number | null>,
    min: number,
    max: number,
    width: number,
    height: number
  ) {
    const points = values.map((value, index) => ({ value, index }));
    if (points.filter((point) => Number.isFinite(point.value)).length <= 1) {
      return "";
    }

    const x = d3
      .scaleLinear()
      .domain([0, values.length - 1])
      .range([0, width]);
    const y = d3
      .scaleLinear()
      .domain([min, max === min ? max + 1 : max])
      .range([height, 0]);

    return (
      d3
        .line<{ value: number | null; index: number }>()
        .defined((point) => Number.isFinite(point.value))
        .x((point) => x(point.index))
        .y((point) => y(point.value as number))
        .curve(d3.curveMonotoneX)(points) || ""
    );
  }

  let monthKey = $derived($month || now().format("YYYY-MM"));
  let selectedMonthLabel = $derived(dayjs(monthKey + "-01").format("MMM YYYY"));
  let activeMonthlyReview = $derived(
    isCurrentMonthlyReview(monthlyReview, monthKey) ? monthlyReview : null
  );
  let reviewTrend = $derived(displayedTrend(activeMonthlyReview));
  let reviewSurplusState = $derived(surplusState(activeMonthlyReview));
  let reviewPerformance = $derived(performanceRows(activeMonthlyReview));
  let reviewHasActivity = $derived(hasRecordedActivity(activeMonthlyReview));
  let reviewLoading = $derived(monthlyReviewLoading && !activeMonthlyReview);
  let currentBudget = $derived(budgetsByMonth[monthKey]);
  let flowTerminalCount = $derived(
    (activeMonthlyReview?.flow_graph?.nodes || []).filter(
      (node) =>
        !(activeMonthlyReview?.flow_graph?.links || []).some((link) => link.source === node.id)
    ).length
  );
  let flowChartHeight = $derived(flowCanvasHeight(flowTerminalCount));

  $effect(() => {
    const selectedMonth = monthKey;
    untrack(() => loadMonthlyReview(selectedMonth));
  });

  $effect(() => {
    if (!activeMonthlyReview) {
      flowRenderer.reset();
    }
  });

  $effect(() => {
    if (activeMonthlyReview) {
      sankeyEmpty = flowState(activeMonthlyReview.flow_graph) === "empty";
    }
  });

  $effect(() => {
    if (activeMonthlyReview && sankeyEmpty) {
      flowRenderer.update(
        activeMonthlyReview.flow_graph,
        flowSignature(activeMonthlyReview),
        "empty"
      );
    }
  });

  let lastFlowHeight = 0;
  $effect(() => {
    const height = flowChartHeight;
    untrack(() => {
      if (!activeMonthlyReview || sankeyEmpty || lastFlowHeight === height) {
        return;
      }
      lastFlowHeight = height;
      flowRenderer.reset();
      renderMonthlyFlow(activeMonthlyReview);
    });
  });

  let checkingHistory = $derived(_.sortBy(checkingBalanceTimeline, ["month", "account"]));
  let checkingMonths = $derived(_.uniq(checkingHistory.map((point) => point.month)));
  let checkingAccounts = $derived(_.uniq(checkingHistory.map((point) => point.account)));
  let checkingAccountSeries = $derived(
    checkingAccounts.map((account, index) => ({
      account,
      label: account.split(":").at(-1) || account,
      color: categoryColor(account, index),
      values: checkingMonths.map(
        (historyMonth) =>
          checkingHistory.find((point) => point.month === historyMonth && point.account === account)
            ?.balance ?? null
      )
    }))
  );
  let checkingAllValues = $derived(
    _.flatMap(checkingAccountSeries, (series) => series.values).filter(
      (value): value is number => value != null
    )
  );
  let checkingMin = $derived(_.min(checkingAllValues) ?? 0);
  let checkingMax = $derived(_.max(checkingAllValues) ?? 0);
  let checkingHasHistory = $derived(checkingMonths.length >= 2 && checkingAllValues.length >= 2);
  let checkingState: WidgetState = $derived(checkingHasHistory ? "ready" : "insufficient-data");
  let checkingValueTicks = $derived(checkingHasHistory ? valueTicks(checkingMin, checkingMax) : []);
  let checkingDateTicks = $derived(checkingHasHistory ? monthLabels(checkingMonths, 5) : []);
  let checkingTotal = $derived(
    _.sumBy(_.values(checkingBalances), (breakdown) => breakdown.marketAmount)
  );

  let monthlyNetworth = $derived(
    _.chain(networthTimeline)
      .groupBy((point) => dayjs(point.date).format("YYYY-MM"))
      .values()
      .map((points) => _.last(points))
      .sortBy((point) => dayjs(point.date).valueOf())
      .takeRight(12)
      .value()
  );
  let networthSeries = $derived(monthlyNetworth.map((point) => networthValue(point)));
  let latestNetworthPoint = $derived(_.last(networthTimeline) || networthOverview);
  let currentNetworthValue = $derived(latestNetworthPoint ? networthValue(latestNetworthPoint) : 0);
  let networthHistoryMonths = $derived(monthlyNetworth.length);
  let networthHasHistory = $derived(networthSeries.length >= 2);
  let networthTrendState: WidgetState = $derived(
    networthHasHistory ? "ready" : "insufficient-data"
  );
  let networthMin = $derived(_.min(networthSeries) ?? 0);
  let networthMax = $derived(_.max(networthSeries) ?? 0);
  let networthValueTicks = $derived(networthHasHistory ? valueTicks(networthMin, networthMax) : []);
  let networthDateTicks = $derived(
    networthHasHistory
      ? monthLabels(
          monthlyNetworth.map((point) => dayjs(point.date).format("YYYY-MM")),
          5
        )
      : []
  );

  let networthPoints = $derived(
    networthTimeline.map((point) => ({ date: dayjs(point.date), value: networthValue(point) }))
  );
  let liabilitiesTotal = $derived(totalLiabilities(liabilityBreakdowns));
  let networthSummary = $derived(
    networthPoints.length >= 2
      ? networthComposition({
          networth: currentNetworthValue,
          checking: checkingTotal,
          liabilities: liabilitiesTotal
        })
      : null
  );
  let networthDeltaRows = $derived(
    networthPoints.length >= 2 ? networthDeltas(networthPoints, now()) : []
  );
  let compositionRows = $derived(
    (networthSummary?.slices ?? []).filter(
      (slice) => slice.key !== "liabilities" || liabilitiesTotal > 0
    )
  );

  function compositionLabel(key: "investments" | "checking" | "liabilities") {
    switch (key) {
      case "investments":
        return $t("nav.investments");
      case "checking":
        return $t("dashboard.checking");
      default:
        return $t("dashboard.liabilities");
    }
  }

  function deltaLabel(key: "month" | "year" | "twelveMonths") {
    switch (key) {
      case "month":
        return $t("dashboard.thisMonth");
      case "year":
        return $t("dashboard.sinceJanuary");
      default:
        return $t("dashboard.lastTwelveMonths");
    }
  }

  let networthHoverIndex = $state<number | null>(null);
  let checkingHoverIndex = $state<number | null>(null);

  let networthHover = $derived.by(() => {
    const index = networthHoverIndex;
    const count = monthlyNetworth.length;
    if (index == null || index >= count) {
      return null;
    }
    const value = networthSeries[index];
    if (!Number.isFinite(value)) {
      return null;
    }
    return {
      x: count > 1 ? (index / (count - 1)) * 420 : 210,
      y: valueToY(value, networthMin, networthMax, heroChartHeight),
      left: tooltipPercent(index, count),
      align: tooltipAlign(index, count),
      label: dayjs(monthlyNetworth[index].date).format("MMM YYYY"),
      value
    };
  });

  let checkingHover = $derived.by(() => {
    const index = checkingHoverIndex;
    const count = checkingMonths.length;
    if (index == null || index >= count) {
      return null;
    }

    const points = checkingAccountSeries
      .map((series) => {
        const value = series.values[index];
        return value == null
          ? null
          : {
              label: series.label,
              color: series.color,
              value,
              y: valueToY(value, checkingMin, checkingMax, heroChartHeight)
            };
      })
      .filter((point): point is NonNullable<typeof point> => point != null);

    if (!points.length) {
      return null;
    }

    return {
      x: count > 1 ? (index / (count - 1)) * 420 : 210,
      left: tooltipPercent(index, count),
      align: tooltipAlign(index, count),
      label: formatMonthLabel(checkingMonths[index]),
      points,
      total: _.sumBy(points, (point) => point.value)
    };
  });

  type InsightView = {
    tone: InsightTone;
    title: string;
    description: string;
    deltaLabel: string;
    href?: string;
  };

  function insightView(candidate: InsightCandidate): InsightView {
    const money = (value?: number) => (value == null ? "" : formatCurrencyWithSymbol(value));
    const percent = (value?: number) => (value == null ? "" : formatPercentage(value, 1));

    switch (candidate.rule) {
      case "group-spike":
        return {
          tone: candidate.tone,
          title: $t("dashboard.insight.groupSpikeTitle", { group: candidate.label ?? "" }),
          description: $t("dashboard.insight.groupSpikeBody", {
            amount: money(candidate.amount),
            month: selectedMonthLabel,
            baseline: money(candidate.baseline)
          }),
          deltaLabel: money(candidate.amount),
          href: "/expense/monthly"
        };
      case "expense-shift":
        return {
          tone: candidate.tone,
          title: $t(
            candidate.direction === "up"
              ? "dashboard.insight.expenseShiftUpTitle"
              : "dashboard.insight.expenseShiftDownTitle"
          ),
          description: $t("dashboard.insight.expenseShiftBody", {
            amount: money(candidate.amount),
            month: selectedMonthLabel,
            baseline: money(candidate.baseline)
          }),
          deltaLabel: money(candidate.amount),
          href: "/expense/monthly"
        };
      case "income-shift":
        return {
          tone: candidate.tone,
          title: $t(
            candidate.direction === "up"
              ? "dashboard.insight.incomeShiftUpTitle"
              : "dashboard.insight.incomeShiftDownTitle"
          ),
          description: $t("dashboard.insight.incomeShiftBody", {
            amount: money(candidate.amount),
            month: selectedMonthLabel,
            baseline: money(candidate.baseline)
          }),
          deltaLabel: money(candidate.amount),
          href: "/income"
        };
      case "savings-rate":
        return {
          tone: candidate.tone,
          title: $t(
            candidate.direction === "up"
              ? "dashboard.insight.savingsRateUpTitle"
              : "dashboard.insight.savingsRateDownTitle"
          ),
          description: $t("dashboard.insight.savingsRateBody", {
            rate: percent(candidate.amount),
            baseline: percent(candidate.baseline)
          }),
          deltaLabel: percent(candidate.amount)
        };
      case "budget-overshoot":
        return candidate.score >= 1
          ? {
              tone: candidate.tone,
              title: $t("dashboard.insight.budgetOverTitle", { account: candidate.label ?? "" }),
              description: $t("dashboard.insight.budgetOverBody", {
                amount: money(candidate.amount),
                budget: money(candidate.baseline),
                percent: percent(candidate.ratio)
              }),
              deltaLabel: money(candidate.amount),
              href: "/expense/budget"
            }
          : {
              tone: candidate.tone,
              title: $t("dashboard.insight.budgetNearTitle", { account: candidate.label ?? "" }),
              description: $t("dashboard.insight.budgetNearBody", {
                amount: money(candidate.amount),
                budget: money(candidate.baseline),
                percent: percent(candidate.ratio)
              }),
              deltaLabel: percent(candidate.ratio),
              href: "/expense/budget"
            };
      case "recurring-overdue":
        return {
          tone: candidate.tone,
          title: $t("dashboard.insight.recurringOverdueTitle", {
            payee: candidate.label ?? ""
          }),
          description: $t("dashboard.insight.recurringOverdueBody", {
            date: candidate.date ? dayjs(candidate.date).format("MMM D, YYYY") : ""
          }),
          deltaLabel: money(candidate.amount),
          href: "/cash_flow/recurring"
        };
      case "networth-jump":
        return {
          tone: candidate.tone,
          title: $t(
            candidate.direction === "up"
              ? "dashboard.insight.networthJumpUpTitle"
              : "dashboard.insight.networthJumpDownTitle"
          ),
          description: $t("dashboard.insight.networthJumpBody", {
            amount: money(candidate.amount),
            market:
              activeMonthlyReview?.performance_state === "ready"
                ? money(activeMonthlyReview.investment_market_movement)
                : $t("common.notAvailable"),
            contributions: money(activeMonthlyReview?.investment_contributions)
          }),
          deltaLabel: money(candidate.amount)
        };
    }
  }

  let insightCandidates = $derived(
    activeMonthlyReview && reviewHasActivity
      ? buildInsights({
          month: monthKey,
          isCurrentMonth: monthKey === now().format("YYYY-MM"),
          hasIncome: activeMonthlyReview.has_income_postings,
          hasExpenses: activeMonthlyReview.has_expense_postings,
          comparisons: activeMonthlyReview.comparison_trend ?? [],
          budget: currentBudget,
          sequences: recurringSequences,
          networthPoints,
          now: now()
        })
      : []
  );
  let insights: InsightView[] = $derived(insightCandidates.map(insightView));
  let noActivityInsight: InsightView | null = $derived(
    activeMonthlyReview && !reviewHasActivity
      ? {
          tone: "neutral",
          title: $t("dashboard.noRecordedActivity"),
          description: $t("dashboard.noPostingsForMonth", { month: selectedMonthLabel }),
          deltaLabel: $t("dashboard.insight.noActivityDelta")
        }
      : null
  );
  let calmInsight = $derived.by(() => {
    if (!activeMonthlyReview || !reviewHasActivity || insights.length > 0) {
      return null;
    }

    const coverage = comparisonCoverage(activeMonthlyReview.comparison_trend ?? []);
    const state = calmState({
      hasIncome: activeMonthlyReview.has_income_postings,
      hasExpenses: activeMonthlyReview.has_expense_postings,
      incomeComparable: coverage.income,
      expenseComparable: coverage.expenses,
      savingsComparable: coverage.savingsRate
    });

    switch (state) {
      case "all-clear":
        return {
          title: $t("dashboard.insight.emptyTitle", { month: selectedMonthLabel }),
          description: $t("dashboard.insight.emptyBody")
        };
      case "insufficient-history":
        return {
          title: $t("dashboard.insight.emptyHistoryTitle"),
          description: $t("dashboard.insight.emptyHistoryBody")
        };
      case "missing-income":
        return {
          title: $t("dashboard.insight.emptyPartialTitle"),
          description: $t("dashboard.insight.emptyMissingIncome")
        };
      case "missing-expenses":
        return {
          title: $t("dashboard.insight.emptyPartialTitle"),
          description: $t("dashboard.insight.emptyMissingExpenses")
        };
      default:
        return {
          title: $t("dashboard.insight.emptyPartialTitle"),
          description: $t("dashboard.insight.emptyMissingBoth")
        };
    }
  });

  let recentExpenseTotals = $derived(
    _.chain(cashFlows)
      .takeRight(3)
      .map((cashFlow) => cashFlow.expenses)
      .filter((value) => value > 0)
      .value()
  );
  let averageMonthlyExpense = $derived(
    recentExpenseTotals.length ? _.mean(recentExpenseTotals) : 0
  );
  let reserveState: WidgetState = $derived(
    averageMonthlyExpense > 0 ? "ready" : "insufficient-data"
  );
  let reserveMonths = $derived(
    reserveState === "ready" ? checkingTotal / averageMonthlyExpense : 0
  );

  let budgetPressure = $derived(
    _.chain(currentBudget?.accounts || [])
      .filter((account) => account.forecast > 0)
      .map((account, index) => {
        const label = account.account.split(":").at(-1);
        const percent = Math.max(0, Math.round((account.actual / account.forecast) * 100));

        return {
          label,
          percent,
          warning: percent >= 70,
          ...categoryVisual(label, index),
          tone:
            account.actual / account.forecast > 0.9
              ? "negative"
              : account.actual / account.forecast > 0.7
                ? "warning"
                : "positive"
        };
      })
      .orderBy(["percent"], ["desc"])
      .take(3)
      .value()
  );
  let budgetState: WidgetState = $derived(
    !currentBudget
      ? "insufficient-data"
      : !currentBudget.accounts?.some((account) => account.forecast > 0)
        ? "not-configured"
        : budgetPressure.length
          ? "ready"
          : "insufficient-data"
  );

  let recurringOutlook = $derived(
    transactionSequences
      .map((sequence) => {
        const schedule = nextUnpaidSchedule(sequence);
        if (!schedule) {
          return null;
        }

        return {
          label: sequence.key,
          amount: schedule.amount,
          date: schedule.scheduled,
          icon: scheduleIcon(schedule)
        };
      })
      .filter((item) => item != null)
      .slice(0, 3)
  );
  let recurringState: WidgetState = $derived(
    recurringOutlook.length ? "ready" : "insufficient-data"
  );

  let goalProgress = $derived(
    goalSummaries.slice(0, 3).map((goal) => ({
      name: goal.name,
      percent: goal.target === 0 ? 0 : Math.round((goal.current / goal.target) * 100)
    }))
  );
  let goalState: WidgetState = $derived(
    goalSummaries.length ? (goalProgress.length ? "ready" : "insufficient-data") : "not-configured"
  );

  let hasDashboardData = $derived(
    cashFlows.length > 0 ||
      !_.isEmpty(checkingBalances) ||
      checkingBalanceTimeline.length > 0 ||
      goalSummaries.length > 0 ||
      transactionSequences.length > 0 ||
      !_.isEmpty(budgetsByMonth) ||
      !_.isEmpty(liabilityBreakdowns) ||
      networthTimeline.length > 0 ||
      currentNetworthValue !== 0 ||
      transactions.length > 0
  );
  let isEmpty = $derived(loadError || !hasDashboardData);
</script>

{#if isEmpty}
  <section class="section">
    <div class="paisa-empty-state">
      <div class="paisa-empty-state__copy">
        <p class="paisa-kicker">{$t("nav.overview")}</p>
        <h2>
          {loadError
            ? $t("dashboard.preview.serverErrorTitle")
            : $t("dashboard.preview.firstJournalTitle")}
        </h2>
        <p>
          {#if loadError}
            <!-- eslint-disable-next-line svelte/no-at-html-tags -->
            {@html $t("dashboard.preview.apiUnreachable", { url: "http://localhost:7500" })}
          {:else}
            {$t("dashboard.preview.cockpit")}
          {/if}
        </p>
        <ol>
          {#if loadError}
            <li>
              <!-- eslint-disable-next-line svelte/no-at-html-tags -->
              {@html $t("dashboard.preview.startBackend", { command: ".\\paisa.exe serve" })}
            </li>
            <li>
              <!-- eslint-disable-next-line svelte/no-at-html-tags -->
              {@html $t("dashboard.preview.keepDev", { command: "npm run dev" })}
            </li>
            <li>{$t("dashboard.preview.reload")}</li>
          {:else}
            <li>{$t("dashboard.preview.configure")}</li>
            <li>{$t("dashboard.preview.addEntries")}</li>
            <li>{$t("dashboard.preview.loadDemo")}</li>
          {/if}
        </ol>
        <div class="buttons">
          <a href="/more/config" class="button is-light"
            >{$t("dashboard.preview.openConfiguration")}</a
          >
          <a href="/ledger/editor" class="button is-light"
            >{$t("dashboard.preview.openLedgerEditor")}</a
          >
          {#if !loadError}
            <button onclick={(_event) => initDemo()} class="button is-link" type="button">
              {$t("dashboard.preview.loadDemoButton")}
            </button>
          {/if}
        </div>
      </div>
    </div>
  </section>
{:else}
  <section class="section pt-0 px-0">
    <div class="paisa-dashboard__toolbar">
      <button
        bind:this={customizeButtonEl}
        class="button is-small is-light"
        type="button"
        data-testid="preview-customize"
        onclick={() => (showDashboardSettings = true)}
      >
        <span class="icon is-small"><i class="fas fa-gear"></i></span>
        <span>{$t("dashboard.customize")}</span>
      </button>
    </div>
    <div class="paisa-dashboard" data-testid="preview-dashboard">
      {#if dashboardLayout.visible.hero}
        <div
          class="paisa-dashboard__section paisa-dashboard__hero"
          data-testid="preview-section-hero"
        >
          <div class="paisa-dashboard__hero-top">
            <div class="paisa-dashboard__hero-summary">
              <div class="paisa-hero-summary">
                <div>
                  <div class="paisa-dashboard__label">{$t("dashboard.totalNetWorth")}</div>
                  <div class="paisa-dashboard__amount">
                    {formatCurrencyWithSymbol(currentNetworthValue)}
                  </div>
                </div>

                {#if networthSummary}
                  <div class="paisa-hero-composition">
                    <div class="paisa-hero-composition__head">
                      <span>{$t("dashboard.composition")}</span>
                      {#if latestNetworthPoint}
                        <em
                          >{$t("dashboard.pricesAsOf", {
                            date: dayjs(latestNetworthPoint.date).format("MMM D, YYYY")
                          })}</em
                        >
                      {/if}
                    </div>
                    {#if networthSummary.grossAssets > 0}
                      <div class="paisa-hero-composition__bar">
                        {#each networthSummary.slices.filter((slice) => slice.barShare > 0) as slice}
                          <i
                            class:is-checking={slice.key === "checking"}
                            class:is-liabilities={slice.key === "liabilities"}
                            style={`width: ${slice.barShare * 100}%`}
                          ></i>
                        {/each}
                      </div>
                    {/if}
                    <div class="paisa-hero-composition__rows">
                      {#each compositionRows as slice}
                        <div class="paisa-hero-composition__row">
                          <i class={"paisa-hero-composition__dot is-" + slice.key}></i>
                          <span>{compositionLabel(slice.key)}</span>
                          <b class:is-negative={slice.value < 0}
                            >{formatCurrencyWithSymbol(slice.value)}</b
                          >
                          <em>{slice.share != null ? formatPercentage(slice.share, 1) : ""}</em>
                        </div>
                      {/each}
                    </div>
                  </div>

                  {#if networthDeltaRows.length}
                    <div class="paisa-hero-deltas">
                      {#each networthDeltaRows as delta}
                        <div class="paisa-hero-delta">
                          <span>{deltaLabel(delta.key)}</span>
                          <b class:is-negative={delta.delta < 0}>
                            {delta.delta < 0 ? "↓" : "↑"}
                            {formatCurrencyWithSymbol(Math.abs(delta.delta))}
                          </b>
                          <em class:is-negative={delta.delta < 0}
                            >{delta.percent != null ? formatPercentage(delta.percent, 1) : ""}</em
                          >
                        </div>
                      {/each}
                    </div>
                  {/if}
                {/if}
              </div>
            </div>

            <div class="paisa-dashboard__trend-group">
              <div class="paisa-spark-card paisa-spark-card--hero">
                <div class="paisa-spark-card__meta">
                  <div>
                    <span>{$t("dashboard.netWorth")}</span>
                    <strong>{formatCurrencyWithSymbol(currentNetworthValue)}</strong>
                  </div>
                  <div class="paisa-spark-card__change">
                    {#if networthHasHistory}
                      {$t("dashboard.months", { count: networthHistoryMonths })}
                    {:else}
                      {$t("common.needMoreHistory")}
                    {/if}
                  </div>
                </div>
                {#if networthTrendState === "ready"}
                  <div class="paisa-spark-card__chart">
                    <div class="paisa-spark-card__y-axis">
                      {#each networthValueTicks as tick}
                        <span style={`top: calc(${tick.top}% - 0.55rem);`}>{tick.label}</span>
                      {/each}
                    </div>
                    <div class="paisa-spark-card__plot">
                      <svg
                        viewBox={`0 0 420 ${heroChartHeight}`}
                        class="paisa-sparkline paisa-sparkline--hero"
                        role="img"
                        aria-label={`${$t("dashboard.netWorth")}: ${formatCurrencyWithSymbol(
                          currentNetworthValue
                        )}`}
                      >
                        {#each networthValueTicks as tick}
                          <line
                            x1="0"
                            y1={tick.y}
                            x2="420"
                            y2={tick.y}
                            class="paisa-sparkline__grid"
                          />
                        {/each}
                        <path
                          d={pathForValues(
                            networthSeries,
                            networthMin,
                            networthMax,
                            420,
                            heroChartHeight
                          )}
                          class="is-equity"
                          vector-effect="non-scaling-stroke"
                        />
                        {#if networthHover}
                          <line
                            class="paisa-sparkline__guide"
                            x1={networthHover.x}
                            y1="0"
                            x2={networthHover.x}
                            y2={heroChartHeight}
                          />
                          <circle
                            class="paisa-sparkline__point"
                            cx={networthHover.x}
                            cy={networthHover.y}
                            r="4"
                          />
                        {/if}
                        <rect
                          role="presentation"
                          class="paisa-sparkline__surface"
                          x="0"
                          y="0"
                          width="420"
                          height={heroChartHeight}
                          onpointermove={(event) =>
                            (networthHoverIndex = hoverIndexFromEvent(
                              event,
                              monthlyNetworth.length
                            ))}
                          onpointerleave={() => (networthHoverIndex = null)}
                          onpointercancel={() => (networthHoverIndex = null)}
                        />
                      </svg>
                      {#if networthHover}
                        <div
                          class="paisa-chart-tooltip"
                          class:is-start={networthHover.align === "start"}
                          class:is-end={networthHover.align === "end"}
                          aria-hidden="true"
                          style={networthHover.align === "center"
                            ? `left: ${networthHover.left}%`
                            : undefined}
                        >
                          <span class="paisa-chart-tooltip__month">{networthHover.label}</span>
                          <strong>{formatCurrencyWithSymbol(networthHover.value)}</strong>
                        </div>
                      {/if}
                      <div class="paisa-spark-card__x-axis">
                        {#each networthDateTicks as label}
                          <span>{label}</span>
                        {/each}
                      </div>
                    </div>
                  </div>
                {:else}
                  <div class="paisa-spark-card__empty">
                    {$t("dashboard.networthTrendInsufficient")}
                  </div>
                {/if}
              </div>

              <div class="paisa-spark-card paisa-spark-card--hero">
                <div class="paisa-spark-card__meta">
                  <div>
                    <span>{$t("dashboard.checking")}</span>
                    <strong>{formatCurrencyWithSymbol(checkingTotal)}</strong>
                  </div>
                  <div class="paisa-spark-card__change">
                    {#if checkingHasHistory}
                      {$t("dashboard.accounts", { count: checkingAccounts.length })}
                    {:else}
                      {$t("common.needMoreHistory")}
                    {/if}
                  </div>
                </div>
                {#if checkingState === "ready"}
                  <div class="paisa-spark-card__chart">
                    <div class="paisa-spark-card__y-axis">
                      {#each checkingValueTicks as tick}
                        <span style={`top: calc(${tick.top}% - 0.55rem);`}>{tick.label}</span>
                      {/each}
                    </div>
                    <div class="paisa-spark-card__plot">
                      <svg
                        viewBox={`0 0 420 ${heroChartHeight}`}
                        class="paisa-sparkline paisa-sparkline--hero"
                        role="img"
                        aria-label={`${$t("dashboard.checking")}: ${formatCurrencyWithSymbol(
                          checkingTotal
                        )}`}
                      >
                        {#each checkingValueTicks as tick}
                          <line
                            x1="0"
                            y1={tick.y}
                            x2="420"
                            y2={tick.y}
                            class="paisa-sparkline__grid"
                          />
                        {/each}
                        {#each checkingAccountSeries as series}
                          <path
                            d={pathForValues(
                              series.values,
                              checkingMin,
                              checkingMax,
                              420,
                              heroChartHeight
                            )}
                            style={`stroke: ${series.color}`}
                            vector-effect="non-scaling-stroke"
                          />
                        {/each}
                        {#if checkingHover}
                          <line
                            class="paisa-sparkline__guide"
                            x1={checkingHover.x}
                            y1="0"
                            x2={checkingHover.x}
                            y2={heroChartHeight}
                          />
                          {#each checkingHover.points as point}
                            <circle
                              class="paisa-sparkline__point"
                              style={`stroke: ${point.color}`}
                              cx={checkingHover.x}
                              cy={point.y}
                              r="4"
                            />
                          {/each}
                        {/if}
                        <rect
                          role="presentation"
                          class="paisa-sparkline__surface"
                          x="0"
                          y="0"
                          width="420"
                          height={heroChartHeight}
                          onpointermove={(event) =>
                            (checkingHoverIndex = hoverIndexFromEvent(
                              event,
                              checkingMonths.length
                            ))}
                          onpointerleave={() => (checkingHoverIndex = null)}
                          onpointercancel={() => (checkingHoverIndex = null)}
                        />
                      </svg>
                      {#if checkingHover}
                        <div
                          class="paisa-chart-tooltip"
                          class:is-start={checkingHover.align === "start"}
                          class:is-end={checkingHover.align === "end"}
                          aria-hidden="true"
                          style={checkingHover.align === "center"
                            ? `left: ${checkingHover.left}%`
                            : undefined}
                        >
                          <span class="paisa-chart-tooltip__month">{checkingHover.label}</span>
                          {#each checkingHover.points as point}
                            <span class="paisa-chart-tooltip__row">
                              <i style={`background: ${point.color}`}></i>
                              {point.label}
                              <b>{formatCurrencyWithSymbol(point.value)}</b>
                            </span>
                          {/each}
                          {#if checkingHover.points.length > 1}
                            <span class="paisa-chart-tooltip__row is-total">
                              {$t("dashboard.total")}
                              <b>{formatCurrencyWithSymbol(checkingHover.total)}</b>
                            </span>
                          {/if}
                        </div>
                      {/if}
                      <div class="paisa-spark-card__x-axis">
                        {#each checkingDateTicks as label}
                          <span>{label}</span>
                        {/each}
                      </div>
                      {#if checkingAccountSeries.length > 1}
                        <div class="paisa-spark-card__legend">
                          {#each checkingAccountSeries as series}
                            <span><i style={`background: ${series.color}`}></i>{series.label}</span>
                          {/each}
                        </div>
                      {/if}
                    </div>
                  </div>
                {:else}
                  <div class="paisa-spark-card__empty">
                    {$t("dashboard.checkingTrendInsufficient")}
                  </div>
                {/if}
              </div>
            </div>
          </div>
        </div>
      {/if}

      {#if dashboardLayout.visible.monthlyReview}
        <div class="paisa-dashboard__section" data-testid="preview-section-monthly-review">
          <div class="paisa-review">
            <div class="paisa-review__header">
              <div>
                <div class="paisa-zone__title">{$t("dashboard.monthlyReview")}</div>
                <div class="paisa-zone__subtle">
                  {selectedMonthLabel}{activeMonthlyReview && !activeMonthlyReview.period_complete
                    ? ` · ${$t("dashboard.inProgress")}`
                    : ""}
                </div>
              </div>
              {#if activeMonthlyReview}
                <div class="paisa-review__status">
                  {activeMonthlyReview.period_complete
                    ? $t("dashboard.periodComplete")
                    : $t("dashboard.monthToDate")}
                </div>
              {/if}
            </div>

            {#if reviewLoading}
              <div class="paisa-zone__empty">
                <strong>{$t("dashboard.loadingMonth", { month: selectedMonthLabel })}</strong>
              </div>
            {:else if monthlyReviewError}
              <div class="paisa-zone__empty">
                <strong>{$t("dashboard.reviewLoadError")}</strong>
                <p>{$t("dashboard.reviewLoadErrorHint")}</p>
              </div>
            {:else if !activeMonthlyReview}
              <div class="paisa-zone__empty">
                <strong>{$t("dashboard.reviewUnavailable")}</strong>
              </div>
            {:else}
              {#if reviewHasActivity}
                <div class="paisa-review__metrics">
                  <div class="paisa-review__metric">
                    <span>{$t("dashboard.netIncomeAfterTax")}</span>
                    <strong
                      >{formatCurrencyWithSymbol(activeMonthlyReview.net_income_after_tax)}</strong
                    >
                    <small>
                      {activeMonthlyReview.has_income_postings
                        ? $t("dashboard.taxAmount", {
                            amount: formatCurrencyWithSymbol(activeMonthlyReview.net_tax)
                          })
                        : $t("dashboard.noRecordedIncome")}
                    </small>
                  </div>
                  <div class="paisa-review__metric">
                    <span>{$t("dashboard.surplusDeficit")}</span>
                    {#if reviewSurplusState === "ready"}
                      <strong class:is-negative={activeMonthlyReview.surplus < 0}
                        >{formatCurrencyWithSymbol(activeMonthlyReview.surplus)}</strong
                      >
                      <small>{$t("dashboard.netIncomeMinusExpenses")}</small>
                    {:else}
                      <strong class="is-muted">{$t("common.notAvailable")}</strong>
                      <small>
                        {reviewSurplusState === "income-missing"
                          ? $t("dashboard.noIncomeThisMonth")
                          : reviewSurplusState === "expense-missing"
                            ? $t("dashboard.noExpensesThisMonth")
                            : $t("dashboard.noIncomeOrExpensesThisMonth")}
                      </small>
                    {/if}
                  </div>
                  <div class="paisa-review__metric">
                    <span>{$t("dashboard.netExpense")}</span>
                    <strong
                      >{activeMonthlyReview.has_expense_postings
                        ? formatCurrencyWithSymbol(activeMonthlyReview.net_expense)
                        : $t("common.notAvailable")}</strong
                    >
                    <small
                      >{activeMonthlyReview.has_expense_postings
                        ? $t("dashboard.excludesTax")
                        : $t("dashboard.noRecordedExpenses")}</small
                    >
                  </div>
                </div>

                <div class="paisa-review__trend">
                  <div class="paisa-zone__subtle">{$t("dashboard.netIncomeLastThreeMonths")}</div>
                  <div class="paisa-review__trend-values">
                    {#each reviewTrend as point}
                      <div class="paisa-review__trend-point" class:is-mtd={point.isMonthToDate}>
                        <span>{dayjs(point.month + "-01").format("MMM YYYY")}</span>
                        <strong
                          >{point.value != null
                            ? formatCurrencyWithSymbol(point.value)
                            : $t("common.notAvailable")}</strong
                        >
                        {#if point.isMonthToDate}
                          <small>{$t("dashboard.monthToDate")}</small>
                        {:else if point.value != null && point.baseline != null}
                          <small
                            class:is-positive={point.value >= point.baseline}
                            class:is-negative={point.value < point.baseline}
                          >
                            {point.value >= point.baseline ? "↑" : "↓"}
                            {formatCurrencyWithSymbol(Math.abs(point.value - point.baseline))}
                          </small>
                        {:else}
                          <small>{$t("dashboard.noComparableMonth")}</small>
                        {/if}
                      </div>
                    {/each}
                  </div>
                </div>

                <div class="paisa-review__flow">
                  <div class="paisa-review__performance-header">
                    <div class="paisa-zone__subtle">{$t("dashboard.postedMoneyFlow")}</div>
                    <a href="/cash_flow/yearly" class="secondary-link paisa-link-with-arrow"
                      >{$t("dashboard.openYearlyFlow")} <i class="fas fa-arrow-right"></i></a
                    >
                  </div>
                  {#if sankeyEmpty}
                    <div class="paisa-zone__empty">
                      <strong>{$t("dashboard.noPostedFlows")}</strong>
                      <p>{$t("dashboard.noPostingsToConnect")}</p>
                    </div>
                  {:else}
                    <div class="paisa-review__flow-canvas">
                      <svg
                        id="d3-expense-flow"
                        height={flowChartHeight}
                        use:flowCanvas={activeMonthlyReview}
                      ></svg>
                    </div>
                  {/if}
                </div>
              {:else}
                <div class="paisa-review__no-activity">
                  <strong>{$t("dashboard.noRecordedActivity")}</strong>
                  <p>
                    {$t("dashboard.noPostingsForMonth", { month: selectedMonthLabel })}
                  </p>
                </div>
              {/if}

              <div class="paisa-review__performance">
                <div class="paisa-review__performance-header">
                  <div class="paisa-zone__subtle">{$t("nav.investments")}</div>
                  {#if reviewPerformance.asOf}
                    <div class="paisa-zone__subtle">
                      {$t("dashboard.pricesAsOf", {
                        date: dayjs(reviewPerformance.asOf).format("MMM D, YYYY")
                      })}
                    </div>
                  {/if}
                </div>

                <div class="paisa-review__investment-drivers">
                  <div>
                    <span>{$t("dashboard.netContributions")}</span><strong
                      >{formatCurrencyWithSymbol(
                        activeMonthlyReview.investment_contributions
                      )}</strong
                    ><small>{$t("dashboard.nonCheckingAssets")}</small>
                  </div>
                  <div>
                    <span>{$t("dashboard.marketMovement")}</span><strong
                      >{activeMonthlyReview.performance_state === "ready"
                        ? formatCurrencyWithSymbol(activeMonthlyReview.investment_market_movement)
                        : $t("common.notAvailable")}</strong
                    ><small>{$t("dashboard.rankedPositions")}</small>
                  </div>
                  <div>
                    <span>{$t("dashboard.dividends")}</span><strong
                      >{formatCurrencyWithSymbol(activeMonthlyReview.dividend_income)}</strong
                    ><small>{$t("dashboard.totalReturnComponent")}</small>
                  </div>
                </div>

                {#if activeMonthlyReview.performance_state === "ready" && reviewPerformance.best.length}
                  <div class="paisa-review__performers">
                    <div class="paisa-review__performer-group">
                      <div class="paisa-zone__subtle">{$t("dashboard.best")}</div>
                      {#each reviewPerformance.best as performer}
                        {@const name = positionName(performer.account)}
                        <div class="paisa-review__performer">
                          <span
                            >{name.label}{#if name.displayName && name.displayName !== name.label}
                              ({name.displayName}){/if}</span
                          >
                          <strong
                            class:is-positive={performer.total_return_percent >= 0}
                            class:is-negative={performer.total_return_percent < 0}
                          >
                            {formatPercentage(performer.total_return_percent / 100, 2)}
                          </strong>
                          {#if performer.dividend_income}
                            <small
                              >{$t("dashboard.dividendsAmount", {
                                amount: formatCurrencyWithSymbol(performer.dividend_income)
                              })}</small
                            >
                          {/if}
                        </div>
                      {/each}
                    </div>
                    <div class="paisa-review__performer-group">
                      <div class="paisa-zone__subtle">{$t("dashboard.weakest")}</div>
                      {#each reviewPerformance.weakest as performer}
                        {@const name = positionName(performer.account)}
                        <div class="paisa-review__performer">
                          <span
                            >{name.label}{#if name.displayName && name.displayName !== name.label}
                              ({name.displayName}){/if}</span
                          >
                          <strong
                            class:is-positive={performer.total_return_percent >= 0}
                            class:is-negative={performer.total_return_percent < 0}
                          >
                            {formatPercentage(performer.total_return_percent / 100, 2)}
                          </strong>
                          {#if performer.dividend_income}
                            <small
                              >{$t("dashboard.dividendsAmount", {
                                amount: formatCurrencyWithSymbol(performer.dividend_income)
                              })}</small
                            >
                          {/if}
                        </div>
                      {/each}
                    </div>
                  </div>
                {:else}
                  <div class="paisa-zone__empty">
                    <strong
                      >{$t("dashboard.investmentPerformanceUnavailable", {
                        month: selectedMonthLabel
                      })}</strong
                    >
                    <p>
                      {$t("dashboard.insufficientPrices")}
                    </p>
                  </div>
                {/if}
              </div>
            {/if}
          </div>
        </div>
      {/if}

      {#if dashboardLayout.visible.insights}
        <div class="paisa-dashboard__section" data-testid="preview-section-insights">
          <div class="paisa-dashboard__band paisa-dashboard__band--review">
            <div class="paisa-zone paisa-zone--insights">
              <DashboardSectionHeader title={$t("nav.insights")} subtle={selectedMonthLabel}>
                {#snippet right()}
                  <a href="/expense/monthly" class="secondary-link paisa-link-with-arrow"
                    >{$t("dashboard.viewAllInsights")} <i class="fas fa-arrow-right"></i></a
                  >
                {/snippet}
              </DashboardSectionHeader>

              {#if reviewLoading}
                <div class="paisa-zone__empty">
                  <strong>{$t("dashboard.loadingMonth", { month: selectedMonthLabel })}</strong>
                </div>
              {:else if noActivityInsight}
                <div class="paisa-insights">
                  <article class="paisa-insight paisa-insight--neutral">
                    <div class="paisa-insight__icon">
                      <span class="icon"><i class="fas fa-circle-info"></i></span>
                    </div>
                    <div class="paisa-insight__copy">
                      <div class="paisa-insight__title">{noActivityInsight.title}</div>
                      <div class="paisa-insight__text">{noActivityInsight.description}</div>
                      <div class="paisa-insight__delta">{noActivityInsight.deltaLabel}</div>
                    </div>
                  </article>
                </div>
              {:else if insights.length > 0}
                <div class="paisa-insights">
                  {#each insights as insight}
                    <article class={"paisa-insight paisa-insight--" + insight.tone}>
                      <div class="paisa-insight__icon">
                        <span class="icon">
                          <i
                            class={"fas " +
                              (insight.tone === "positive"
                                ? "fa-arrow-trend-up"
                                : insight.tone === "warning"
                                  ? "fa-triangle-exclamation"
                                  : insight.tone === "negative"
                                    ? "fa-arrow-trend-down"
                                    : "fa-circle-info")}
                          ></i>
                        </span>
                      </div>
                      <div class="paisa-insight__copy">
                        <div class="paisa-insight__title">{insight.title}</div>
                        <div class="paisa-insight__text">{insight.description}</div>
                        <div class="paisa-insight__delta">{insight.deltaLabel}</div>
                        {#if insight.href}
                          <a
                            class="secondary-link paisa-link-with-arrow paisa-insight__link"
                            href={insight.href}
                            >{$t("dashboard.insight.openDetails")}
                            <i class="fas fa-arrow-right"></i></a
                          >
                        {/if}
                      </div>
                    </article>
                  {/each}
                </div>
              {:else if calmInsight}
                <div class="paisa-zone__empty">
                  <strong>{calmInsight.title}</strong>
                  <p>{calmInsight.description}</p>
                </div>
              {/if}
            </div>

            <div class="paisa-zone paisa-zone--goals">
              <DashboardSectionHeader
                title={$t("dashboard.goalProgress")}
                subtle={$t("dashboard.currentStatus")}
              >
                {#snippet right()}
                  <a href="/more/goals" class="secondary-link paisa-link-with-arrow"
                    >{$t("dashboard.viewAllGoals")} <i class="fas fa-arrow-right"></i></a
                  >
                {/snippet}
              </DashboardSectionHeader>
              {#if goalState === "ready"}
                <div class="paisa-mini-list">
                  {#each goalProgress as goal, index}
                    <div class="paisa-mini-list__goal">
                      <div class="is-flex is-justify-content-space-between">
                        <span>{goal.name}</span>
                        <strong>{goal.percent}%</strong>
                      </div>
                      <div class="paisa-mini-list__track">
                        <div
                          class="paisa-mini-list__fill positive"
                          style={`width: ${Math.min(goal.percent, 100)}%; background: ${categoryColor(
                            goal.name,
                            index
                          )};`}
                        ></div>
                      </div>
                    </div>
                  {/each}
                </div>
              {:else if goalState === "not-configured"}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.noGoalsConfigured")}</strong>
                  <p>{$t("dashboard.createGoals")}</p>
                </div>
              {:else}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.goalProgressNotReady")}</strong>
                  <p>{$t("dashboard.goalNeedsData")}</p>
                </div>
              {/if}
            </div>
          </div>
        </div>
      {/if}

      {#if dashboardLayout.visible.support}
        <div class="paisa-dashboard__section" data-testid="preview-section-support">
          <div class="paisa-dashboard__band paisa-dashboard__band--support paisa-surface-split">
            <div class="paisa-support">
              <div class="paisa-support__header">
                <div class="paisa-zone__title">{$t("dashboard.cashReserve")}</div>
                <div class="paisa-zone__subtle">{$t("dashboard.current")}</div>
              </div>
              <div class="paisa-support__value">{formatCurrencyWithSymbol(checkingTotal)}</div>
              {#if reserveState === "ready"}
                <div class="paisa-support__text">
                  {$t("dashboard.reserveMonths", {
                    count: reserveMonths,
                    value: formatFloat(reserveMonths)
                  })}
                </div>
                <div class="paisa-progress">
                  <div
                    class="paisa-progress__fill"
                    style={`width: ${Math.min((reserveMonths / 9) * 100, 100)}%`}
                  ></div>
                </div>
                <div class="paisa-progress__ticks">
                  <span>0</span>
                  <span>{$t("dashboard.months3")}</span>
                  <span>{$t("dashboard.months6")}</span>
                  <span>{$t("dashboard.months9plus")}</span>
                </div>
              {:else}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.needExpenseHistory")}</strong>
                  <p>{$t("dashboard.needExpenseHistoryHint")}</p>
                </div>
              {/if}
            </div>

            <div class="paisa-support">
              <div class="paisa-support__header">
                <div class="paisa-zone__title">{$t("dashboard.budgetPressure")}</div>
                <div class="paisa-zone__subtle">{selectedMonthLabel}</div>
              </div>
              {#if budgetState === "ready"}
                <div class="paisa-mini-list">
                  {#each budgetPressure as budget}
                    <div class="paisa-mini-list__row">
                      <span class="paisa-mini-list__label">
                        <span class="icon" style={`color: ${budget.color};`}>
                          <i class={"fas " + budget.icon}></i>
                        </span>
                        <span>{budget.label}</span>
                      </span>
                      <div class="paisa-mini-list__meter">
                        <div class="paisa-mini-list__track">
                          <div
                            class={"paisa-mini-list__fill " + budget.tone}
                            style={`width: ${Math.min(budget.percent, 100)}%`}
                          ></div>
                        </div>
                        <strong>{budget.percent}%</strong>
                        {#if budget.warning}
                          <span class="paisa-mini-list__alert">!</span>
                        {/if}
                      </div>
                    </div>
                  {/each}
                </div>
                <a href="/expense/budget" class="secondary-link paisa-mini-list__link"
                  >{$t("dashboard.viewAllBudgets")}</a
                >
              {:else if budgetState === "not-configured"}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.noBudgetConfigured")}</strong>
                  <p>{$t("dashboard.createBudgetLines")}</p>
                  <a
                    href="/expense/budget"
                    class="secondary-link paisa-mini-list__link paisa-zone__empty-link"
                    >{$t("dashboard.setUpBudget")}</a
                  >
                </div>
              {:else}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.noBudgetData", { month: selectedMonthLabel })}</strong>
                  <p>{$t("dashboard.budgetPressureHint")}</p>
                </div>
              {/if}
            </div>

            <div class="paisa-support">
              <div class="paisa-support__header">
                <div class="paisa-zone__title">{$t("dashboard.recurringOutlook")}</div>
                <div class="paisa-zone__subtle">{$t("dashboard.next7Days")}</div>
              </div>
              {#if recurringState === "ready"}
                <div class="paisa-mini-list">
                  {#each recurringOutlook as recurring}
                    <div class="paisa-mini-list__row paisa-mini-list__row--recurring">
                      <span class="is-flex is-align-items-center" style="gap: 0.55rem;">
                        <span class={"icon paisa-recurring-icon " + recurring.icon.color}>
                          <i class={"fas " + recurring.icon.icon}></i>
                        </span>
                        <span>{recurring.label}</span>
                      </span>
                      <div class="is-flex is-align-items-center" style="gap: 0.85rem;">
                        <strong>{formatCurrencyWithSymbol(recurring.amount)}</strong>
                        <span class="paisa-zone__subtle">{recurring.date.format("MMM D")}</span>
                      </div>
                    </div>
                  {/each}
                </div>
                <a href="/cash_flow/recurring" class="secondary-link paisa-mini-list__link"
                  >{$t("dashboard.viewAllRecurring")}</a
                >
              {:else}
                <div class="paisa-support__empty">
                  <strong>{$t("dashboard.noRecurringOutlook")}</strong>
                  <p>{$t("dashboard.recurringHint")}</p>
                </div>
              {/if}
            </div>
          </div>
        </div>
      {/if}

      {#if dashboardLayout.visible.recentTransactions && transactions.length > 0}
        <PreviewRecentTransactions {transactions} />
      {/if}

      <div class="paisa-dashboard__section paisa-dashboard__footer">
        <span>{$t("dashboard.liveSnapshot")}</span>
        <span>{$t("dashboard.lastUpdated", { time: now().format("HH:mm") })}</span>
      </div>
    </div>
  </section>
{/if}

<PreviewDashboardSettings
  bind:open={showDashboardSettings}
  layout={dashboardLayout}
  onchange={updateDashboardLayout}
  returnFocusTo={customizeButtonEl}
/>

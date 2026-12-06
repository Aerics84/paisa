import * as d3 from "d3";
import type { Dayjs } from "dayjs";
import chroma from "chroma-js";
import _ from "lodash";
import {
  forEachMonth,
  formatCurrency,
  formatCurrencyCrude,
  type Posting,
  skipTicks,
  tooltip,
  restName,
  firstName,
  monthDays,
  rem,
  lastName,
  type Legend
} from "$lib/utils";
import COLORS, { expenseCategoryColor, expenseChildColor, white } from "$lib/colors";
import { get, type Readable, type Unsubscriber, type Writable } from "svelte/store";
import { iconify } from "$lib/icon";
import {
  breakdownLabelWidth,
  byExpenseGroup,
  expenseColorKey,
  expenseColorKeys,
  expenseGroup,
  formatBreakdownLabel,
  hasExpenseChildGroups,
  pieData,
  ROOT_EXPENSE_SCOPE
} from "$lib/expense";

export function renderCalendar(
  month: string,
  expenses: Posting[],
  z: d3.ScaleOrdinal<string, string, never>,
  scope: string = ROOT_EXPENSE_SCOPE
) {
  const id = "#d3-current-month-expense-calendar";

  const alpha = d3.scaleLinear().range([0.3, 1]);
  const expensesByDay: Record<string, Posting[]> = {};
  const { days, monthStart, monthEnd } = monthDays(month);
  _.each(days, (d) => {
    expensesByDay[d.format("YYYY-MM-DD")] = _.filter(
      expenses,
      (e) => e.date.isSame(d, "day") && !!expenseColorKey(e, scope)
    );
  });

  const expensesByDayTotal = _.mapValues(expensesByDay, (ps) => _.sumBy(ps, (p) => p.amount));

  alpha.domain(d3.extent(_.values(expensesByDayTotal)));

  const root = d3.select(id);
  const dayDivs = root.select("div.days").selectAll("div").data(days);

  const tooltipContent = (d: Dayjs) => {
    const es = expensesByDay[d.format("YYYY-MM-DD")];
    if (_.isEmpty(es)) {
      return null;
    }
    const total = _.sumBy(es, (p) => p.amount);
    return tooltip(
      es.map((p) => {
        return [
          [iconify(restName(p.account), { group: firstName(p.account) })],
          [p.payee, "is-clipped"],
          [formatCurrency(p.amount), "has-text-weight-bold has-text-right"]
        ];
      }),
      { total: formatCurrency(total), header: es[0].date.format("DD MMM YYYY") }
    );
  };

  const dayDiv = dayDivs
    .join("div")
    .attr("class", "date p-1")
    .style("position", "relative")
    .attr("data-tippy-content", tooltipContent)
    .style("visibility", (d) =>
      d.isBefore(monthStart) || d.isAfter(monthEnd) ? "hidden" : "visible"
    );

  dayDiv
    .selectAll("span.day")
    .data((d) => [d])
    .join("span")
    .attr("class", "day has-text-grey-dark")
    .style("position", "absolute")
    .text((d) => d.date().toString());

  dayDiv
    .selectAll("span.total")
    .data((d) => [d])
    .join("span")
    .attr("class", "total is-size-7 has-text-weight-bold")
    .style("position", "absolute")
    .style("bottom", "-5px")
    .style("color", (d) =>
      chroma(COLORS.lossText)
        .alpha(alpha(expensesByDayTotal[d.format("YYYY-MM-DD")]))
        .hex()
    )
    .text((d) => {
      const total = expensesByDayTotal[d.format("YYYY-MM-DD")];
      if (total > 0) {
        return formatCurrencyCrude(total);
      }
      return "";
    });

  const width = 35;
  const height = 50;

  dayDiv
    .selectAll("svg")
    .data((d) => [d])
    .join("svg")
    .attr("width", width)
    .attr("height", height)
    .attr("viewBox", [-width / 2, -height / 2, width, height])
    .attr("style", "max-width: 100%; height: auto; height: intrinsic;")
    .selectAll("path")
    .data((d) => pieData(expensesByDay[d.format("YYYY-MM-DD")], scope))
    .join("path")
    .attr("fill", function (d) {
      return z(d.data.scope);
    })
    .attr("d", (arc) => {
      return d3.arc().innerRadius(13).outerRadius(17)(arc as any);
    });
}

export function colorScale(postings: Posting[]) {
  const scopes = expenseColorKeys(postings);
  const range = scopes.map((scope) => {
    const parts = scope.split(":");
    const root = parts[1];
    const rootColor = expenseCategoryColor(root);
    return parts.length === 2 ? rootColor : expenseChildColor(rootColor, scope);
  });
  return d3.scaleOrdinal<string>().domain(scopes).range(range);
}

export function resolveExpenseColor(z: d3.ScaleOrdinal<string, string, never>, scope: string) {
  return z.domain().includes(scope) ? z(scope) : z(lastName(scope));
}

export function renderMonthlyExpensesTimeline(
  postings: Posting[],
  selectedGroupsStore: Writable<string[] | null>,
  monthStore: Writable<string>,
  dateRangeStore: Readable<{ from: Dayjs; to: Dayjs }>
): {
  z: d3.ScaleOrdinal<string, string, never>;
  destroy: Unsubscriber;
  legends: Legend[];
  selectAll: (selected: boolean) => void;
} {
  const id = "#d3-monthly-expense-timeline";
  const timeFormat = "MMM-YYYY";
  const MAX_BAR_WIDTH = rem(40);
  const svg = d3.select(id),
    margin = { top: rem(15), right: rem(40), bottom: rem(60), left: rem(40) },
    width =
      document.getElementById(id.substring(1)).parentElement.clientWidth -
      margin.left -
      margin.right,
    height = +svg.attr("height") - margin.top - margin.bottom,
    g = svg.append("g").attr("transform", "translate(" + margin.left + "," + margin.top + ")");

  const groups = _.chain(postings)
    .map((posting) => expenseGroup(posting, ROOT_EXPENSE_SCOPE))
    .compact()
    .uniq()
    .sort()
    .value();

  const defaultValues = _.zipObject(
    groups,
    _.map(groups, () => 0)
  );

  const z = colorScale(postings);

  const [start, end] = d3.extent(_.map(postings, (p) => p.date));

  if (!start) {
    return {
      z: z,
      destroy: () => {
        // void
      },
      legends: [],
      selectAll: () => {
        // void
      }
    };
  }

  const ms = _.groupBy(postings, (p) => p.date.format(timeFormat));
  const ys = _.chain(postings)
    .groupBy((p) => p.date.format("YYYY"))
    .map((ps, k) => {
      const trend = _.chain(ps)
        .groupBy((posting) => expenseGroup(posting, ROOT_EXPENSE_SCOPE))
        .map((ps, g) => {
          let months = 12;
          if (start.format("YYYY") == k) {
            months -= start.month();
          }

          if (end.format("YYYY") == k) {
            months -= 11 - end.month();
          }

          return [g, _.sum(_.map(ps, (p) => p.amount)) / months];
        })
        .fromPairs()
        .value();

      return [k, _.merge({}, defaultValues, trend)];
    })
    .fromPairs()
    .value();

  interface Point {
    month: string;
    timestamp: Dayjs;
    [key: string]: number | string | Dayjs;
  }

  const points: Point[] = [];

  forEachMonth(start, end, (month) => {
    const postings = ms[month.format(timeFormat)] || [];
    const values = _.chain(postings)
      .groupBy((posting) => expenseGroup(posting, ROOT_EXPENSE_SCOPE))
      .map((postings, key) => [key, _.sum(_.map(postings, (p) => p.amount))])
      .fromPairs()
      .value();

    points.push(
      _.merge(
        {
          timestamp: month,
          month: month.format(timeFormat),
          postings: postings,
          trend: {}
        },
        defaultValues,
        values
      )
    );
  });

  const x = d3.scaleBand().range([0, width]).paddingInner(0.1).paddingOuter(0);
  const y = d3.scaleLinear().range([height, 0]);

  const tooltipContent = (allowedGroups: string[]) => {
    return (d: d3.SeriesPoint<Record<string, number>>) => {
      let grandTotal = 0;
      return tooltip(
        _.flatMap(allowedGroups, (key) => {
          const total = (d.data as any)[key];
          if (total > 0) {
            grandTotal += total;
            return [
              [
                iconify(key, { group: "Expenses" }),
                [formatCurrency(total), "has-text-weight-bold has-text-right"]
              ]
            ];
          }
          return [];
        }),
        { total: formatCurrency(grandTotal), header: (d.data.timestamp as any).format("MMM YYYY") }
      );
    };
  };

  const xAxis = g.append("g").attr("class", "axis x");
  const yAxis = g.append("g").attr("class", "axis y");
  const yAxisRight = g.append("g").attr("class", "axis y");

  const bars = g.append("g");
  const line1 = g
    .append("path")
    .attr("fill", "none")
    .attr("stroke", white())
    .attr("stroke-width", "2px")
    .attr("stroke-linecap", "round");

  const line2 = g
    .append("path")
    .attr("fill", "none")
    .attr("stroke", COLORS.expenses)
    .attr("stroke-width", "2px")
    .attr("stroke-linecap", "round")
    .attr("stroke-dasharray", "4 6");

  let firstRender = true;
  const supportsSvgTransformTransitions =
    typeof document !== "undefined" &&
    typeof (document.createElementNS("http://www.w3.org/2000/svg", "g") as SVGGElement).transform
      ?.baseVal?.consolidate === "function";

  const render = (selectedGroups: string[] | null, dateRange: { from: Dayjs; to: Dayjs }) => {
    const allowedGroups = selectedGroups === null ? groups : selectedGroups;
    const allowedPoints = _.filter(
      points,
      (p) => p.timestamp.isSameOrBefore(dateRange.to) && p.timestamp.isSameOrAfter(dateRange.from)
    );
    const sum = (p: Point) => _.sum(_.map(allowedGroups, (k) => p[k]));
    x.domain(allowedPoints.map((p) => p.month));
    y.domain([0, d3.max(allowedPoints, sum) ?? 0]);

    const animate = !firstRender && supportsSvgTransformTransitions;
    const t = animate ? svg.transition().duration(750) : null;
    firstRender = false;

    const xAxisSelection = xAxis.attr("transform", "translate(0," + height + ")");
    const xAxisTarget: any = t ? xAxisSelection.transition(t) : xAxisSelection;
    xAxisTarget.call(
      d3
        .axisBottom(x)
        .ticks(5)
        .tickFormat(skipTicks(30, x, (d) => d.toString()))
    );
    xAxis
      .selectAll("text")
      .attr("y", 10)
      .attr("x", -8)
      .attr("dy", ".35em")
      .attr("transform", "rotate(-45)")
      .style("text-anchor", "end");

    const yAxisTarget: any = t ? yAxis.transition(t) : yAxis;
    yAxisTarget.call(d3.axisLeft(y).tickSize(-width).tickFormat(formatCurrencyCrude));

    const yAxisRightSelection = yAxisRight.attr("transform", "translate(" + width + ",0)");
    const yAxisRightTarget: any = t ? yAxisRightSelection.transition(t) : yAxisRightSelection;
    yAxisRightTarget.call(d3.axisRight(y).tickFormat(formatCurrencyCrude));

    const path = d3
      .line<Point>()
      .curve(d3.curveStepAfter)
      .x((p) => x(p.month))
      .y((p) => {
        const total = _.chain(ys[p.timestamp.format("YYYY")])
          .pick(allowedGroups)
          .values()
          .sum()
          .value();

        return y(total);
      })(allowedPoints);

    line1.attr("d", path);
    line2.attr("d", path);

    bars
      .selectAll("g")
      .data(
        d3.stack().offset(d3.stackOffsetDiverging).keys(allowedGroups)(
          allowedPoints as { [key: string]: number }[]
        ),
        (d: any) => d.key
      )
      .join(
        (enter) =>
          enter.append("g").attr("fill", function (d) {
            return z(`${ROOT_EXPENSE_SCOPE}:${d.key}`);
          }),
        (update) => {
          const target: any = t ? update.transition(t) : update;
          return target;
        },
        (exit) =>
          t
            ? exit
                .selectAll("rect")
                .transition(t)
                .attr("y", y.range()[0])
                .attr("height", 0)
                .remove()
            : exit.remove()
      )
      .selectAll("rect")
      .data(
        (d) => d,
        (d: any) => d.data.timestamp.format("YYYY-MM")
      )
      .join(
        (enter) => {
          const rects = enter
            .append("rect")
            .attr("class", "zoomable")
            .on("click", (_event, data) => {
              const timestamp: Dayjs = data.data.timestamp as any;
              monthStore.set(timestamp.format("YYYY-MM"));
            })
            .attr("data-tippy-content", tooltipContent(allowedGroups))
            .attr("x", function (d) {
              return (
                x((d.data as any).month) +
                (x.bandwidth() - Math.min(x.bandwidth(), MAX_BAR_WIDTH)) / 2
              );
            })
            .attr("width", Math.min(x.bandwidth(), MAX_BAR_WIDTH))
            .attr("y", y.range()[0]);

          const target: any = t ? rects.transition(t) : rects;
          return target
            .attr("y", function (d: any) {
              return y(d[1]);
            })
            .attr("height", function (d: any) {
              return y(d[0]) - y(d[1]);
            });
        },
        (update) => {
          const target: any = t ? update.transition(t) : update;
          return target
            .attr("data-tippy-content", tooltipContent(allowedGroups))
            .attr("width", Math.min(x.bandwidth(), MAX_BAR_WIDTH))
            .attr("x", function (d: any) {
              return (
                x((d.data as any).month) +
                (x.bandwidth() - Math.min(x.bandwidth(), MAX_BAR_WIDTH)) / 2
              );
            })
            .attr("y", function (d: any) {
              return y(d[1]);
            })
            .attr("height", function (d: any) {
              return y(d[0]) - y(d[1]);
            });
        },
        (exit) => exit.remove()
      );
  };

  const legends = groups.map(
    (group) =>
      ({
        label: iconify(group, { group: "Expenses" }),
        color: z(`${ROOT_EXPENSE_SCOPE}:${group}`),
        shape: "square",
        onClick: () => {
          const current = get(selectedGroupsStore);
          const selected = current === null ? groups : current;
          const next = selected.includes(group)
            ? selected.filter((candidate) => candidate !== group)
            : [...selected, group];
          selectedGroupsStore.set(next.length === groups.length ? null : next);
        }
      }) as Legend
  );

  const applySelection = (selectedGroups: string[] | null) => {
    legends.forEach((legend, i) => {
      legend.selected = selectedGroups === null || selectedGroups.includes(groups[i]);
    });
  };

  render(get(selectedGroupsStore), get(dateRangeStore));
  applySelection(get(selectedGroupsStore));

  const dateRangeUnsubscribe = dateRangeStore.subscribe((dateRange) =>
    render(get(selectedGroupsStore), dateRange)
  );
  const selectedGroupsUnsubscribe = selectedGroupsStore.subscribe((selectedGroups) => {
    render(selectedGroups, get(dateRangeStore));
    applySelection(selectedGroups);
  });

  const selectAll = (selected: boolean) => selectedGroupsStore.set(selected ? null : []);

  return {
    z: z,
    destroy: () => {
      dateRangeUnsubscribe();
      selectedGroupsUnsubscribe();
    },
    legends,
    selectAll
  };
}

export function renderCurrentExpensesBreakdown(
  z: d3.ScaleOrdinal<string, string, never>,
  options: { onDrilldown?: (scope: string) => void } = {}
) {
  const id = "#d3-current-month-breakdown";
  const BAR_HEIGHT = rem(20);
  const svg = d3.select(id),
    margin = { top: 0, right: rem(25), bottom: rem(20), left: rem(100) },
    g = svg.append("g").attr("transform", "translate(" + margin.left + "," + margin.top + ")");

  const x = d3.scaleLinear();
  const y = d3.scaleBand().paddingInner(0.1).paddingOuter(0);

  const xAxis = g.append("g").attr("class", "axis y");
  const yAxis = g.append("g").attr("class", "axis y dark");

  const bar = g.append("g");

  return (postings: Posting[], scope: string = ROOT_EXPENSE_SCOPE) => {
    interface Point {
      category: string;
      scope: string;
      postings: Posting[];
      total: number;
      expandable: boolean;
    }

    const categories = byExpenseGroup(postings, scope);
    const keys = _.chain(categories)
      .sortBy((c) => c.total)
      .map((c) => c.category)
      .value();

    const points = _.map(_.values(categories), (point) => ({
      ...point,
      expandable: scope === ROOT_EXPENSE_SCOPE && hasExpenseChildGroups(postings, point.scope)
    }));
    const total = _.sumBy(points, (p) => p.total);
    const rightLabel = (d: Point) => formatBreakdownLabel(d.total, total);
    const textWidth = breakdownLabelWidth(points.map(rightLabel), rem(135));
    const width = Math.max(
      0,
      document.getElementById(id.substring(1)).parentElement.clientWidth -
        margin.left -
        margin.right -
        textWidth
    );
    x.range([0, width]);

    const height = BAR_HEIGHT * keys.length;
    svg.attr("height", height + margin.top + margin.bottom);

    y.domain(keys);
    x.domain([0, d3.max(points, (p) => p.total) || 0]);
    y.range([height, 0]);

    const t = svg.transition().duration(750);

    xAxis
      .attr("transform", "translate(0," + height + ")")
      .transition(t)
      .call(
        d3
          .axisBottom(x)
          .tickSize(-height)
          .tickFormat(skipTicks(60, x, formatCurrencyCrude))
      );

    yAxis
      .transition(t)
      .call(d3.axisLeft(y).tickFormat((g) => iconify(g, { group: "Expenses", suffix: true })));

    const tooltipContent = (d: Point) => {
      const total = _.sumBy(d.postings, (p) => p.amount);
      return tooltip(
        d.postings.map((p) => {
          return [
            p.date.format("DD MMM YYYY"),
            [p.payee, "is-clipped"],
            [formatCurrency(p.amount), "has-text-weight-bold has-text-right"]
          ];
        }),
        {
          total: formatCurrency(total),
          header: `${d.postings[0].date.format("MMM YYYY")} ${d.scope}`
        }
      );
    };

    bar
      .selectAll("rect")
      .data(points, (p: any) => p.category)
      .join(
        (enter) =>
          enter
            .append("rect")
            .attr("fill", function (d) {
              return resolveExpenseColor(z, d.scope);
            })
            .attr("class", (d) => (options.onDrilldown && d.expandable ? "zoomable" : null))
            .attr("data-tippy-content", tooltipContent)
            .on("click", (_event, d) => {
              if (d.expandable) {
                options.onDrilldown?.(d.scope);
              }
            })
            .attr("x", x(0))
            .attr("y", function (d) {
              return y(d.category) + (y.bandwidth() - Math.min(y.bandwidth(), BAR_HEIGHT)) / 2;
            })
            .attr("width", function (d) {
              return x(d.total);
            })
            .attr("height", y.bandwidth()),

        (update) =>
          update
            .attr("fill", function (d) {
              return resolveExpenseColor(z, d.scope);
            })
            .attr("class", (d) => (options.onDrilldown && d.expandable ? "zoomable" : null))
            .attr("data-tippy-content", tooltipContent)
            .on("click", (_event, d) => {
              if (d.expandable) {
                options.onDrilldown?.(d.scope);
              }
            })
            .transition(t)
            .attr("x", x(0))
            .attr("y", function (d) {
              return y(d.category) + (y.bandwidth() - Math.min(y.bandwidth(), BAR_HEIGHT)) / 2;
            })
            .attr("width", function (d) {
              return x(d.total);
            })
            .attr("height", y.bandwidth()),

        (exit) => exit.remove()
      );

    bar
      .selectAll("text")
      .data(points, (p: any) => p.category)
      .join(
        (enter) =>
          enter
            .append("text")
            .attr("text-anchor", "end")
            .attr("dominant-baseline", "middle")
            .attr("y", function (d) {
              return y(d.category) + y.bandwidth() / 2;
            })
            .attr("x", width + textWidth)
            .style("white-space", "pre")
            .style("font-size", "0.928rem")
            .style("font-weight", "bold")
            .style("fill", function (d) {
              return chroma(resolveExpenseColor(z, d.scope)).darken(0.8).hex();
            })
            .attr("class", "is-family-monospace")
            .text(rightLabel),
        (update) =>
          update
            .text(rightLabel)
            .style("fill", function (d) {
              return chroma(resolveExpenseColor(z, d.scope)).darken(0.8).hex();
            })
            .transition(t)
            .attr("x", width + textWidth)
            .attr("y", function (d) {
              return y(d.category) + y.bandwidth() / 2;
            }),
        (exit) => exit.remove()
      );

    return;
  };
}

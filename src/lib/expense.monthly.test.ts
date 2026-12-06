import "../happydom";

import { beforeEach, describe, expect, test } from "bun:test";
import * as d3 from "d3";
import chroma from "chroma-js";
import dayjs from "dayjs";
import isSameOrAfter from "dayjs/plugin/isSameOrAfter";
import isSameOrBefore from "dayjs/plugin/isSameOrBefore";
import { get, writable } from "svelte/store";

import { ROOT_EXPENSE_SCOPE } from "./expense";
import {
  colorScale,
  renderCurrentExpensesBreakdown,
  renderMonthlyExpensesTimeline
} from "./expense/monthly";
import type { Posting } from "./utils";

dayjs.extend(isSameOrBefore);
dayjs.extend(isSameOrAfter);

function posting(date: string, account: string, amount: number): Posting {
  return {
    id: 1,
    transaction_id: `${date}-${account}-${amount}`,
    date: dayjs(date),
    payee: account,
    account,
    commodity: "EUR",
    quantity: amount,
    amount,
    status: "",
    tag_recurring: "",
    tag_period: "",
    tax_category: "",
    tax_category_legacy: "",
    transaction_begin_line: 1,
    transaction_end_line: 1,
    file_name: "main.ledger",
    forecast: false,
    note: "",
    transaction_note: "",
    market_amount: amount,
    balance: amount
  };
}

function mountTimeline() {
  const wrapper = document.createElement("div");
  Object.defineProperty(wrapper, "clientWidth", {
    configurable: true,
    value: 900
  });

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("id", "d3-monthly-expense-timeline");
  svg.setAttribute("width", "100%");
  svg.setAttribute("height", "400");

  wrapper.appendChild(svg);
  document.body.appendChild(wrapper);
}

function mountCurrentMonthBreakdown() {
  const wrapper = document.createElement("div");
  Object.defineProperty(wrapper, "clientWidth", {
    configurable: true,
    value: 900
  });

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("id", "d3-current-month-breakdown");
  svg.setAttribute("width", "100%");

  wrapper.appendChild(svg);
  document.body.appendChild(wrapper);
}

describe("monthly expense timeline interactions", () => {
  const postings = [
    posting("2026-01-05", "Expenses:Food:Groceries", 20),
    posting("2026-01-12", "Expenses:Car:Fuel", 50),
    posting("2026-02-08", "Expenses:Food:Restaurants", 35),
    posting("2026-02-18", "Expenses:Car:Maintenance", 75)
  ];

  beforeEach(() => {
    document.body.innerHTML = "";
    mountTimeline();
  });

  test("timeline categories toggle independently and support all/none", () => {
    const timelineGroups = writable<string[] | null>(null);
    const selectedMonth = writable("2099-01");
    const detailScope = writable(ROOT_EXPENSE_SCOPE);
    const dateRange = writable({
      from: dayjs("2026-01-01"),
      to: dayjs("2026-12-31")
    });

    const { legends, selectAll, destroy } = renderMonthlyExpensesTimeline(
      postings,
      timelineGroups,
      selectedMonth,
      dateRange
    );

    const foodLegend = legends.find((legend) => String(legend.label).includes("Food"));
    const carLegend = legends.find((legend) => String(legend.label).includes("Car"));
    expect(foodLegend).toBeDefined();
    expect(carLegend).toBeDefined();
    expect(foodLegend?.selected).not.toBe(false);
    expect(carLegend?.selected).not.toBe(false);

    foodLegend?.onClick?.(foodLegend);

    expect(get(timelineGroups)).toEqual(["Car"]);
    expect(foodLegend?.selected).toBe(false);
    expect(carLegend?.selected).not.toBe(false);
    expect(get(detailScope)).toBe(ROOT_EXPENSE_SCOPE);

    const barFills = Array.from(
      document.querySelectorAll("#d3-monthly-expense-timeline g[fill]")
    ).map((node) => node.getAttribute("fill"));
    expect(barFills).not.toContain(foodLegend?.color);
    expect(barFills).toContain(carLegend?.color);

    foodLegend?.onClick?.(foodLegend);
    expect(get(timelineGroups)).toBeNull();
    expect(foodLegend?.selected).not.toBe(false);

    selectAll(false);
    expect(get(timelineGroups)).toEqual([]);
    expect(legends.every((legend) => legend.selected === false)).toBe(true);

    selectAll(true);
    expect(get(timelineGroups)).toBeNull();
    expect(legends.every((legend) => legend.selected !== false)).toBe(true);

    const firstBar = document.querySelector("#d3-monthly-expense-timeline rect");
    expect(firstBar).toBeTruthy();

    firstBar?.dispatchEvent(new MouseEvent("click", { bubbles: true }));

    expect(get(selectedMonth)).not.toBe("2099-01");
    expect(get(detailScope)).toBe(ROOT_EXPENSE_SCOPE);

    destroy();
  });
});

describe("monthly expense breakdown drilldown", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
    mountCurrentMonthBreakdown();
  });

  test("only expandable top-level categories trigger drilldown", () => {
    const drilldowns: string[] = [];
    const renderer = renderCurrentExpensesBreakdown(
      d3.scaleOrdinal<string, string>().domain(["Food", "Insurance"]).range(["#0f0", "#f00"]),
      {
        onDrilldown: (scope) => drilldowns.push(scope)
      }
    );

    renderer(
      [
        posting("2026-01-05", "Expenses:Food:Groceries", 20),
        posting("2026-01-06", "Expenses:Food:Restaurants", 35),
        posting("2026-01-07", "Expenses:Insurance", 50)
      ],
      ROOT_EXPENSE_SCOPE
    );

    const bars = Array.from(document.querySelectorAll("#d3-current-month-breakdown rect"));
    expect(bars).toHaveLength(2);
    expect(bars.map((bar) => bar.getAttribute("class"))).toEqual(["zoomable", null]);

    bars[0]?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    bars[1]?.dispatchEvent(new MouseEvent("click", { bubbles: true }));

    expect(drilldowns).toEqual(["Expenses:Food"]);
  });

  test("subcategory detail bars cannot drill deeper", () => {
    const drilldowns: string[] = [];
    const renderer = renderCurrentExpensesBreakdown(
      d3
        .scaleOrdinal<string, string>()
        .domain(["Groceries", "Restaurants"])
        .range(["#0f0", "#f0f"]),
      {
        onDrilldown: (scope) => drilldowns.push(scope)
      }
    );

    renderer(
      [
        posting("2026-01-05", "Expenses:Food:Groceries", 20),
        posting("2026-01-06", "Expenses:Food:Restaurants:Lunch", 35)
      ],
      "Expenses:Food"
    );

    const bars = Array.from(document.querySelectorAll("#d3-current-month-breakdown rect"));
    expect(bars).toHaveLength(2);
    expect(bars.map((bar) => bar.getAttribute("class"))).toEqual([null, null]);

    bars[0]?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    bars[1]?.dispatchEvent(new MouseEvent("click", { bubbles: true }));

    expect(drilldowns).toEqual([]);
  });

  test("updates label color when the same leaf category moves to another scope", () => {
    const z = colorScale([
      posting("2026-01-05", "Expenses:Food:Other", 10),
      posting("2026-01-05", "Expenses:Transport:Other", 10)
    ]);
    const renderer = renderCurrentExpensesBreakdown(z);

    renderer([posting("2026-01-05", "Expenses:Food:Other", 10)], "Expenses:Food");
    renderer([posting("2026-01-05", "Expenses:Transport:Other", 10)], "Expenses:Transport");

    const label = document.querySelector(
      "#d3-current-month-breakdown text.is-family-monospace"
    ) as SVGTextElement;

    expect(label).toBeTruthy();
    expect(chroma(label.style.fill).hex()).toBe(
      chroma(z("Expenses:Transport:Other")).darken(0.8).hex()
    );
  });
});

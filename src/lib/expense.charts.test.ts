import "../happydom";

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, describe, expect, test } from "bun:test";
import dayjs from "dayjs";
import isSameOrAfter from "dayjs/plugin/isSameOrAfter";
import isSameOrBefore from "dayjs/plugin/isSameOrBefore";
import { writable } from "svelte/store";

import { renderMonthlyExpensesTimeline } from "./expense/monthly";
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

function mount(id: string) {
  const wrapper = document.createElement("div");
  Object.defineProperty(wrapper, "clientWidth", { configurable: true, value: 900 });

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("id", id);
  svg.setAttribute("width", "100%");
  svg.setAttribute("height", "400");

  wrapper.appendChild(svg);
  document.body.appendChild(wrapper);
}

function yAxes(id: string) {
  return Array.from(document.querySelectorAll(`#${id} g.axis.y`));
}

function hasRightAxis(axes: Element[]) {
  return axes.some((axis) => axis.getAttribute("transform")?.startsWith("translate("));
}

const postings = [
  posting("2026-01-05", "Expenses:Food:Groceries", 20),
  posting("2026-01-12", "Expenses:Car:Fuel", 50),
  posting("2026-02-08", "Expenses:Food:Restaurants", 35)
];

describe("expense timeline axes", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  test("monthly timeline shows the amount scale on both sides", () => {
    mount("d3-monthly-expense-timeline");
    const { destroy } = renderMonthlyExpensesTimeline(
      postings,
      writable<string[] | null>(null),
      writable("2026-01"),
      writable({ from: dayjs("2026-01-01"), to: dayjs("2026-12-31") })
    );

    const axes = yAxes("d3-monthly-expense-timeline");
    expect(axes.length).toBe(2);
    expect(hasRightAxis(axes)).toBe(true);

    destroy();
  });

  test("yearly timeline defines the amount scale on both sides", () => {
    // happy-dom cannot interpolate SVG transforms, so the yearly renderer is
    // asserted at the source level instead of by rendering it.
    const source = readFileSync(join(__dirname, "expense/yearly.ts"), "utf-8");

    expect(source).toContain("yAxisRight");
    expect(source).toContain("d3.axisRight(y)");
    expect(source).toMatch(/margin = \{ top: 15, right: 40,/);
  });
});

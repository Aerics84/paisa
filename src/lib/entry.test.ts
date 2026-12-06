import { describe, expect, test } from "bun:test";

import { appendSeparator, parseStoredEntry, renderEntry, validateEntry, type Entry } from "./entry";

function entry(overrides: Partial<Entry> = {}): Entry {
  return {
    date: "2026-12-02",
    status: "",
    payee: "Grocery Store",
    note: "",
    postings: [
      { account: "Expenses:Food", amount: "500", commodity: "EUR" },
      { account: "Assets:Checking:SBI", amount: "", commodity: "EUR" }
    ],
    ...overrides
  };
}

function keys(errors: ReturnType<typeof validateEntry>) {
  return errors.map((error) => error.key);
}

describe("entry", () => {
  test("renders a ledger transaction with aligned amounts", () => {
    const text = renderEntry(entry({ status: "*", note: "weekly shopping" }), "ledger");
    const lines = text.split("\n");

    expect(lines[0]).toBe("2026/12/02 * Grocery Store");
    expect(lines[1]).toBe("    ; weekly shopping");
    expect(lines[2]).toMatch(/^ {4}Expenses:Food {2,}500 EUR$/);
    expect(lines[3]).toBe("    Assets:Checking:SBI");
  });

  test("renders a beancount transaction", () => {
    expect(renderEntry(entry({ payee: 'Say "hi"' }), "beancount").split("\n")[0]).toBe(
      '2026-12-02 * "Say \\"hi\\""'
    );
  });

  test("quotes ledger commodities that contain digits", () => {
    const text = renderEntry(
      entry({
        postings: [
          { account: "Assets:Equity", amount: "10", commodity: "NIFTY50" },
          { account: "Assets:Checking", amount: "", commodity: "" }
        ]
      }),
      "ledger"
    );

    expect(text).toContain('10 "NIFTY50"');
  });

  test("skips empty posting rows and strips thousands separators", () => {
    const text = renderEntry(
      entry({
        postings: [
          { account: "Expenses:Rent", amount: "15,000", commodity: "EUR" },
          { account: "", amount: "", commodity: "EUR" },
          { account: "Assets:Checking", amount: "", commodity: "EUR" }
        ]
      }),
      "ledger"
    );

    expect(text.split("\n")).toHaveLength(3);
    expect(text).toContain("15000 EUR");
  });

  test("valid entry has no errors", () => {
    expect(validateEntry(entry(), "ledger")).toEqual([]);
  });

  test("reports missing fields", () => {
    const errors = validateEntry(
      entry({
        date: "",
        payee: " ",
        postings: [{ account: "Expenses:Food", amount: "", commodity: "" }]
      }),
      "ledger"
    );

    expect(keys(errors)).toEqual([
      "ledger.entry.error.dateRequired",
      "ledger.entry.error.payeeRequired",
      "ledger.entry.error.postingsRequired"
    ]);
  });

  test("rejects more than one blank amount and bad amounts", () => {
    const errors = validateEntry(
      entry({
        postings: [
          { account: "A", amount: "", commodity: "" },
          { account: "B", amount: "", commodity: "" },
          { account: "C", amount: "1x", commodity: "" }
        ]
      }),
      "ledger"
    );

    expect(keys(errors)).toContain("ledger.entry.error.amountInvalid");
    expect(keys(errors)).toContain("ledger.entry.error.oneBlank");
    expect(
      errors.find((error) => error.key === "ledger.entry.error.amountInvalid")?.params
    ).toEqual({
      row: 3,
      amount: "1x"
    });
  });

  test("rejects accounts with two consecutive spaces", () => {
    const errors = validateEntry(
      entry({
        postings: [
          { account: "Expenses:Food  Dining", amount: "5", commodity: "EUR" },
          { account: "Assets:Checking", amount: "-5", commodity: "EUR" }
        ]
      }),
      "ledger"
    );

    expect(keys(errors)).toEqual(["ledger.entry.error.accountSpaces"]);
  });

  test("checks balance when every amount is filled", () => {
    const unbalanced = entry({
      postings: [
        { account: "Expenses:Food", amount: "500", commodity: "EUR" },
        { account: "Assets:Checking", amount: "-400", commodity: "EUR" }
      ]
    });

    const errors = validateEntry(unbalanced, "ledger");
    expect(keys(errors)).toEqual(["ledger.entry.error.notBalanced"]);
    expect(errors[0].params).toEqual({ amount: "100 EUR" });

    unbalanced.postings[1].amount = "-500";
    expect(validateEntry(unbalanced, "ledger")).toEqual([]);
  });

  test("beancount requires a commodity on amounts", () => {
    const errors = validateEntry(
      entry({
        postings: [
          { account: "Expenses:Food", amount: "500", commodity: "" },
          { account: "Assets:Checking", amount: "", commodity: "" }
        ]
      }),
      "beancount"
    );

    expect(keys(errors)).toEqual(["ledger.entry.error.commodityRequired"]);
    expect(errors[0].params).toEqual({ row: 1 });
  });

  test("parseStoredEntry round trips a saved entry", () => {
    const saved = entry({ status: "*", note: "n" });
    expect(parseStoredEntry(JSON.stringify(saved))).toEqual(saved);
  });

  test("parseStoredEntry rejects or cleans malformed data", () => {
    expect(parseStoredEntry(null)).toBeNull();
    expect(parseStoredEntry("not json")).toBeNull();
    expect(parseStoredEntry('{"date":"2026-01-01"}')).toBeNull();
    expect(
      parseStoredEntry(
        JSON.stringify({
          date: "yesterday",
          status: "x",
          payee: 1,
          postings: [{ account: "A", amount: 5 }, "junk"]
        })
      )
    ).toEqual({
      date: "",
      status: "",
      payee: "",
      note: "",
      postings: [{ account: "A", amount: "", commodity: "" }]
    });
  });

  test("appendSeparator keeps one blank line between entries", () => {
    expect(appendSeparator("")).toBe("");
    expect(appendSeparator("a")).toBe("\n\n");
    expect(appendSeparator("a\n")).toBe("\n");
    expect(appendSeparator("a\n\n")).toBe("");
  });
});

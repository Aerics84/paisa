import _ from "lodash";

import type { MessageKey, MessageParams } from "./i18n";
import { format } from "./journal";

export type Flavor = "ledger" | "hledger" | "beancount";
export type Status = "" | "*" | "!";

export interface EntryPosting {
  account: string;
  amount: string;
  commodity: string;
}

export interface Entry {
  // YYYY-MM-DD, as produced by <input type="date">
  date: string;
  status: Status;
  payee: string;
  note: string;
  postings: EntryPosting[];
}

/** A validation failure that is translated by the UI. */
export interface EntryError {
  key: MessageKey;
  params?: MessageParams;
}

const AMOUNT = /^[+-]?\d+(\.\d+)?$/;
const EPSILON = 1e-9;

export function normalizeAmount(amount: string) {
  return _.trim(amount).replace(/,/g, "");
}

// Rows where both account and amount are empty are treated as unused.
export function activePostings(entry: Entry) {
  return _.filter(
    entry.postings,
    (p) => !_.isEmpty(_.trim(p.account)) || !_.isEmpty(normalizeAmount(p.amount))
  );
}

// Per commodity sum of the amounts that were filled in.
export function imbalance(entry: Entry): Record<string, number> {
  const sums: Record<string, number> = {};
  for (const p of activePostings(entry)) {
    const amount = normalizeAmount(p.amount);
    if (!AMOUNT.test(amount)) continue;
    const commodity = _.trim(p.commodity);
    sums[commodity] = (sums[commodity] || 0) + Number(amount);
  }
  return sums;
}

export function validateEntry(entry: Entry, flavor: Flavor): EntryError[] {
  const errors: EntryError[] = [];

  if (!/^\d{4}-\d{2}-\d{2}$/.test(entry.date || "")) {
    errors.push({ key: "ledger.entry.error.dateRequired" });
  }

  if (_.isEmpty(_.trim(entry.payee))) {
    errors.push({ key: "ledger.entry.error.payeeRequired" });
  }

  const postings = activePostings(entry);
  if (postings.length < 2) {
    errors.push({ key: "ledger.entry.error.postingsRequired" });
  }

  let blanks = 0;
  postings.forEach((p, i) => {
    const row = i + 1;
    const account = _.trim(p.account);
    const amount = normalizeAmount(p.amount);
    if (_.isEmpty(account)) {
      errors.push({ key: "ledger.entry.error.accountRequired", params: { row } });
    } else if (/\s{2}|\t/.test(account)) {
      errors.push({ key: "ledger.entry.error.accountSpaces", params: { row } });
    }

    if (_.isEmpty(amount)) {
      blanks++;
    } else if (!AMOUNT.test(amount)) {
      errors.push({ key: "ledger.entry.error.amountInvalid", params: { row, amount: p.amount } });
    } else if (flavor === "beancount" && _.isEmpty(_.trim(p.commodity))) {
      errors.push({ key: "ledger.entry.error.commodityRequired", params: { row } });
    }
  });

  if (blanks > 1) {
    errors.push({ key: "ledger.entry.error.oneBlank" });
  }

  if (blanks === 0 && postings.length >= 2) {
    const sums = imbalance(entry);
    // With several commodities the journal tool infers the conversion price,
    // so only a single commodity transaction can be checked here.
    if (_.size(sums) === 1) {
      const [commodity, sum] = _.toPairs(sums)[0];
      if (Math.abs(sum) > EPSILON) {
        const formatted = `${_.round(sum, 8)}${commodity ? " " + commodity : ""}`;
        errors.push({ key: "ledger.entry.error.notBalanced", params: { amount: formatted } });
      }
    }
  }

  return errors;
}

function renderCommodity(commodity: string, flavor: Flavor) {
  if (flavor !== "beancount" && /[^\p{L}_$€£¥₹]/u.test(commodity)) {
    return `"${commodity.replace(/"/g, "")}"`;
  }
  return commodity;
}

function renderPosting(p: EntryPosting, flavor: Flavor) {
  const account = _.trim(p.account);
  const amount = normalizeAmount(p.amount);
  if (_.isEmpty(amount)) {
    return `    ${account}`;
  }
  const commodity = _.trim(p.commodity);
  const value = _.isEmpty(commodity) ? amount : `${amount} ${renderCommodity(commodity, flavor)}`;
  // Two spaces separate the account from the amount; format() aligns it.
  return `    ${account}  ${value}`;
}

export function renderEntry(entry: Entry, flavor: Flavor): string {
  const payee = _.trim(entry.payee).replace(/\s*\n\s*/g, " ");
  let header: string;
  if (flavor === "beancount") {
    const status = entry.status || "*";
    header = `${entry.date} ${status} "${payee.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
  } else {
    const date = entry.date.replace(/-/g, "/");
    header = _.compact([date, entry.status, payee]).join(" ");
  }

  const lines = [header];
  const note = _.trim(entry.note);
  if (!_.isEmpty(note)) {
    for (const line of note.split("\n")) {
      lines.push(`    ; ${_.trim(line)}`);
    }
  }

  for (const p of activePostings(entry)) {
    lines.push(renderPosting(p, flavor));
  }

  return format(lines.join("\n"));
}

// Restores an entry saved with JSON.stringify, dropping anything malformed.
export function parseStoredEntry(raw: string | null): Entry | null {
  if (!raw) return null;
  let value: any;
  try {
    value = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!_.isPlainObject(value) || !_.isArray(value.postings)) return null;

  const str = (v: any) => (_.isString(v) ? v : "");
  const postings = value.postings
    .filter((p: any) => _.isPlainObject(p))
    .map((p: any) => ({
      account: str(p.account),
      amount: str(p.amount),
      commodity: str(p.commodity)
    }));

  return {
    date: /^\d{4}-\d{2}-\d{2}$/.test(value.date) ? value.date : "",
    status: ["", "*", "!"].includes(value.status) ? value.status : "",
    payee: str(value.payee),
    note: str(value.note),
    postings
  };
}

// Text to insert at the end of `doc` so the entry is separated by a blank line.
export function appendSeparator(doc: string) {
  if (doc.length === 0 || doc.endsWith("\n\n")) return "";
  if (doc.endsWith("\n")) return "\n";
  return "\n\n";
}

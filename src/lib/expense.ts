import * as d3 from "d3";
import _ from "lodash";
import { formatCurrency, formatFixedWidthFloat, type Posting } from "./utils";

export const ROOT_EXPENSE_SCOPE = "Expenses";

export function formatBreakdownLabel(amount: number, total: number) {
  return `${formatCurrency(amount)} ${formatFixedWidthFloat((amount / total) * 100, 6)}%`;
}

export function breakdownLabelWidth(labels: string[], minWidth = 135) {
  // Monospace labels need about 8px per character, plus two characters of padding.
  const length = d3.max(labels, (label) => label.length) || 0;
  return Math.max(minWidth, (length + 2) * 8);
}

function scopeParts(scope: string) {
  return scope.split(":").filter(Boolean);
}

function accountParts(posting: Posting | string) {
  const account = typeof posting === "string" ? posting : posting.account;
  return account.split(":").filter(Boolean);
}

export function isInExpenseScope(posting: Posting | string, scope: string = ROOT_EXPENSE_SCOPE) {
  const account = typeof posting === "string" ? posting : posting.account;
  return account === scope || account.startsWith(scope + ":");
}

export function filterExpenseScope(
  expenses: Posting[],
  scope: string = ROOT_EXPENSE_SCOPE
): Posting[] {
  return _.filter(expenses, (expense) => isInExpenseScope(expense, scope));
}

export function childExpenseScope(scope: string, child: string) {
  return `${scope}:${child}`;
}

export function normalizeExpenseDetailScope(scope: string = ROOT_EXPENSE_SCOPE) {
  if (scope === ROOT_EXPENSE_SCOPE || !isInExpenseScope(scope, ROOT_EXPENSE_SCOPE)) {
    return ROOT_EXPENSE_SCOPE;
  }

  const topLevelGroup = expenseTopLevelGroup(scope);
  return topLevelGroup ? childExpenseScope(ROOT_EXPENSE_SCOPE, topLevelGroup) : ROOT_EXPENSE_SCOPE;
}

export function expenseBreadcrumb(scope: string) {
  const parts = scopeParts(scope);
  return parts.map((_part, index) => {
    const value = parts.slice(0, index + 1).join(":");
    return {
      label: parts[index],
      scope: value
    };
  });
}

export function expenseGroup(posting: Posting, scope: string = ROOT_EXPENSE_SCOPE) {
  const scopeDepth = scopeParts(scope).length;
  const parts = accountParts(posting);

  if (!isInExpenseScope(parts.join(":"), scope) || parts.length <= scopeDepth) {
    return null;
  }

  return parts[scopeDepth];
}

export function expenseColorScope(posting: Posting | string, scope: string = ROOT_EXPENSE_SCOPE) {
  const parts = accountParts(posting);
  const scopeDepth = scopeParts(scope).length;
  if (!isInExpenseScope(parts.join(":"), scope) || parts.length <= scopeDepth) {
    return scope;
  }
  return parts.slice(0, scopeDepth + 1).join(":");
}

export function expenseColorKey(posting: Posting, scope: string = ROOT_EXPENSE_SCOPE) {
  return expenseColorScope(posting, scope);
}

export function expenseTopLevelGroup(scope: string) {
  const parts = scopeParts(scope);
  return parts[1] || null;
}

export function expenseColorKeys(expenses: Posting[]) {
  return _.chain(expenses)
    .flatMap((expense) => {
      const parts = accountParts(expense);
      if (parts[0] !== ROOT_EXPENSE_SCOPE) return [];
      return _.range(1, parts.length).map((index) => parts.slice(0, index + 1).join(":"));
    })
    .uniq()
    .sort()
    .value();
}

export function pieData(expenses: Posting[], scope: string = ROOT_EXPENSE_SCOPE) {
  return d3
    .pie<{ category: string; total: number; scope: string }>()
    .value((g) => g.total)
    .sort((a, b) => a.category.localeCompare(b.category))(
    _.values(byExpenseGroup(expenses, scope))
  );
}

export function byExpenseGroup(expenses: Posting[], scope: string = ROOT_EXPENSE_SCOPE) {
  const scoped = filterExpenseScope(expenses, scope);
  const scopeDepth = scopeParts(scope).length;
  // A posting booked directly on the drilled account is not a child, but it
  // must stay in the total when the scope also has real children. A pure leaf
  // scope still has no drilldown, so nothing is emitted there.
  const hasDeeper = scoped.some((expense) => accountParts(expense).length > scopeDepth + 1);

  return _.chain(scoped)
    .groupBy((expense) => {
      const group = expenseGroup(expense, scope);
      if (group !== null) {
        return group;
      }
      const parts = accountParts(expense);
      return hasDeeper && parts.join(":") === scope ? parts[parts.length - 1] : null;
    })
    .omitBy((_ps, category) => category === "null" || category === "undefined")
    .mapValues((ps, category) => {
      return {
        category: category,
        scope: childExpenseScope(scope, category),
        postings: ps,
        total: _.sumBy(ps, (p) => p.amount)
      };
    })
    .value();
}

export function hasExpenseChildGroups(
  expenses: Posting[],
  scope: string = ROOT_EXPENSE_SCOPE
): boolean {
  return !_.isEmpty(byExpenseGroup(expenses, scope));
}

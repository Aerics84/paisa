import _ from "lodash";
import {
  now,
  prefixMinutesSeconds,
  transactionTotal,
  type Transaction,
  type TransactionSchedule,
  type TransactionSequence,
  dueDateIcon
} from "./utils";
import dayjs from "dayjs";
import { parse, type CronExprs } from "@datasert/cronjs-parser";
import { getFutureMatches } from "@datasert/cronjs-matcher";

const end = now().add(36, "month");

function zip(schedules: dayjs.Dayjs[], transactions: Transaction[], key: string, amount: number) {
  let si = 0;
  let ti = 0;
  const transactionSchedules: TransactionSchedule[] = [];

  while (si < schedules.length) {
    const s1 = schedules[si];
    const s2 = schedules[si + 1];
    const t1 = transactions[ti];
    const t2 = transactions[ti + 1];

    if (!t1) {
      transactionSchedules.push({
        key,
        amount,
        scheduled: s1,
        actual: null,
        transaction: null
      });
      si++;
      continue;
    }

    const t1s1diff = Math.abs(t1.date.diff(s1, "day"));
    let t1s2diff = Number.MAX_VALUE;
    if (s2) {
      t1s2diff = Math.abs(t1.date.diff(s2, "day"));
    }

    let t2s1diff = Number.MAX_VALUE;
    if (t2) {
      t2s1diff = Math.abs(t2.date.diff(s1, "day"));
    }

    if (t1s1diff > t2s1diff) {
      transactionSchedules.push({
        key,
        amount: transactionTotal(t1),
        scheduled: t1.date,
        actual: t1.date,
        transaction: t1
      });
      ti++;
    } else if (t1s1diff > t1s2diff) {
      transactionSchedules.push({
        key,
        amount,
        scheduled: s1,
        actual: null,
        transaction: null
      });
      si++;
    } else {
      transactionSchedules.push({
        key,
        amount: transactionTotal(t1),
        scheduled: s1,
        actual: t1.date,
        transaction: t1
      });
      si++;
      ti++;
    }
  }

  return transactionSchedules;
}

export type TransactionSequenceInput = Omit<
  TransactionSequence,
  "schedules" | "pastSchedules" | "futureSchedules" | "schedulesByMonth"
>;

function enrich(ts: TransactionSequenceInput): TransactionSequence {
  const sequence = ts as TransactionSequence;
  const transactions = sequence.transactions.slice().reverse();
  const amount = totalRecurring(sequence);
  const start = transactions[0].date;
  let periodAvailable = false;
  let cron: CronExprs;
  try {
    if (sequence.period != "") {
      cron = parse(prefixMinutesSeconds(sequence.period), { hasSeconds: false });
      const schedules = getFutureMatches(cron, {
        startAt: start.toISOString(),
        endAt: end.toISOString(),
        matchCount: 1,
        timezone: dayjs.tz.guess()
      });
      if (!_.isEmpty(schedules)) {
        periodAvailable = true;
      }
    } else {
      periodAvailable = false;
    }
  } catch {
    periodAvailable = false;
  }

  if (periodAvailable) {
    const schedules = getFutureMatches(cron, {
      startAt: start.toISOString(),
      endAt: end.toISOString(),
      matchCount: 1000,
      timezone: dayjs.tz.guess()
    });

    sequence.schedules = zip(
      _.map(schedules, (s) => dayjs(s)),
      transactions,
      sequence.key,
      amount
    );
  } else {
    const schedules: dayjs.Dayjs[] = _.map(transactions, (t) => t.date);
    let next = _.last(schedules);
    do {
      next = nextDate(sequence, next);
      schedules.push(next);
    } while (schedules.length < 1000 && end.isAfter(next));
    sequence.schedules = zip(schedules, transactions, sequence.key, amount);
  }

  const [past, future] = _.partition(sequence.schedules, (s) => s.scheduled?.isBefore(now()));
  sequence.pastSchedules = past;
  sequence.futureSchedules = future;
  sequence.schedulesByMonth = _.groupBy(
    sequence.schedules,
    (s) => s.scheduled?.format("YYYY-MM") || "NA"
  );
  const firstFuture = _.first(future);
  const lastPast = _.last(past);
  if (firstFuture?.scheduled && lastPast?.scheduled) {
    sequence.interval = firstFuture.scheduled.diff(lastPast.scheduled, "day");
  } else {
    // A sequence can have only past or only future schedules (a stale tag or a
    // 1000-match window that ends before today). Keep a sane fallback instead
    // of throwing inside the dashboard's onMount.
    sequence.interval =
      Number.isFinite(sequence.interval) && sequence.interval > 0 ? sequence.interval : 1;
  }
  return sequence;
}

export function nextUnpaidSchedule(ts: TransactionSequence) {
  const last = _.last(ts.pastSchedules);
  if (last && !last.actual) {
    return last;
  }
  return _.find(ts.futureSchedules, (s) => !s.actual);
}

export function scheduleIcon(schedule: TransactionSchedule) {
  return dueDateIcon(schedule.scheduled, schedule.actual);
}

export function intervalText(ts: TransactionSequence) {
  if (ts.interval >= 7 && ts.interval <= 8) {
    return "weekly";
  }

  if (ts.interval >= 14 && ts.interval <= 16) {
    return "bi-weekly";
  }

  if (ts.interval >= 28 && ts.interval <= 33) {
    return "monthly";
  }

  if (ts.interval >= 87 && ts.interval <= 100) {
    return "quarterly";
  }

  if (ts.interval >= 175 && ts.interval <= 190) {
    return "half-yearly";
  }

  if (ts.interval >= 350 && ts.interval <= 395) {
    return "yearly";
  }

  return `every ${ts.interval} days`;
}

function nextDate(ts: TransactionSequence, date: dayjs.Dayjs) {
  if (ts.interval >= 28 && ts.interval <= 33) {
    return date.add(1, "month");
  }

  if (ts.interval >= 360 && ts.interval <= 370) {
    return date.add(1, "year");
  }

  return date.add(ts.interval, "day");
}

export function totalRecurring(ts: TransactionSequence) {
  const lastTransaction = ts.transactions[0];
  return transactionTotal(lastTransaction);
}

export function enrichTrantionSequence(transactionSequences: TransactionSequenceInput[]) {
  return _.map(transactionSequences, (ts) => enrich(ts));
}

export function sortTrantionSequence(transactionSequences: TransactionSequence[]) {
  return _.chain(transactionSequences)
    .sortBy((ts) => {
      const schedule = nextUnpaidSchedule(ts);
      return schedule ? Math.abs(schedule.scheduled.diff(now())) : Number.MAX_SAFE_INTEGER;
    })
    .value();
}

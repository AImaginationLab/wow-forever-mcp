// The server's dates are calendar dates (YYYY-MM-DD), not moments: they show
// as the same day for every viewer, whatever their time zone.
const CALENDAR_DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const formatter = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", timeZone: "UTC" });

// "2027-01-04" -> "Jan 4". Text that is not a calendar date comes back as it is.
export function calendarDate(value: string): string {
  const m = CALENDAR_DATE.exec(value);
  if (!m) return value;
  const at = new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])));
  return Number.isNaN(at.getTime()) ? value : formatter.format(at);
}

// "Dec 15 – Jan 2"; one day when both ends are the same.
export function dateRange(start: string, end: string): string {
  const from = calendarDate(start);
  const to = calendarDate(end);
  return from === to ? from : `${from} – ${to}`;
}

// 1 -> "1 day", 13 -> "13 days"
export function dayCount(n: number): string {
  return `${n} ${n === 1 ? "day" : "days"}`;
}

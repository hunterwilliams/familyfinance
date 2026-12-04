/** Asia/Bangkok — UTC+7 year-round (Etc/GMT-7). */
const ZONE = 'Asia/Bangkok';

export function bangkokDate(d = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', {
    timeZone: ZONE,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(d);
}

export function bangkokMonth(d = new Date()): string {
  return bangkokDate(d).slice(0, 7);
}

/** Keep a controlled `<input type="month">` on a Gregorian YYYY-MM value. */
export function parseMonthInput(value: string): string | null {
  const v = value.trim();
  const m = /^(\d{4})-(\d{2})$/.exec(v);
  if (!m) return null;
  let year = Number(m[1]);
  const month = Number(m[2]);
  if (month < 1 || month > 12) return null;
  if (year >= 2400) year -= 543;
  if (year < 2000 || year > 2100) return null;
  return `${String(year).padStart(4, '0')}-${m[2]}`;
}

export function shiftMonth(ym: string, delta: number): string {
  const parsed = parseMonthInput(ym) ?? bangkokMonth();
  const year = Number(parsed.slice(0, 4));
  const month = Number(parsed.slice(5, 7));
  const d = new Date(Date.UTC(year, month - 1 + delta, 1));
  const next = `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`;
  return parseMonthInput(next) ?? parsed;
}

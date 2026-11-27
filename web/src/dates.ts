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

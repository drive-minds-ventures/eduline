// Dates for the home page's small calendar, birthdays and flights. Plain YYYY-MM-DD strings, no time zones.
const day = (iso: string) => Date.parse(`${iso}T00:00:00Z`);

/** The days of a month ("2027-02") in weeks from Monday; undefined before the first day. */
export function monthGrid(month: string): (string | undefined)[] {
  const [y, m] = month.split('-').map(Number);
  const before = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7;
  const n = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return [...Array(before).fill(undefined), ...Array.from({ length: n }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`)];
}

/** The flight date of a student ("Нислэгийн огноо" on the visa step), by its field or its name. */
export const isFlight = (code: string, label: string) => code === 'UF_CRM_9_1788082672' || /нислэг|flight/i.test(label);

export interface Birthday<R> { key: string; row: R; /** this year's day */ date: string; days: number; age: number | null }
/** Birthdays from today up to `ahead` days on, soonest first, each student once. 29 February counts as 1 March in other years. */
export function birthdaysIn<R extends { contact?: { values?: Record<string, unknown> } }>(rows: R[], today: string, ahead: number, keyOf: (r: R) => string): Birthday<R>[] {
  const out = new Map<string, Birthday<R>>();
  for (const row of rows) {
    const born = String(row.contact?.values?.BIRTHDATE ?? '').slice(0, 10);
    const key = keyOf(row);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(born) || Number.isNaN(day(born)) || out.has(key)) continue;
    const year = Number(today.slice(0, 4));
    for (const y of [year, year + 1]) {
      const date = new Date(Date.UTC(y, Number(born.slice(5, 7)) - 1, Number(born.slice(8)))).toISOString().slice(0, 10);
      const days = Math.round((day(date) - day(today)) / 864e5);
      if (days < 0 || days > ahead) continue;
      const age = y - Number(born.slice(0, 4));
      out.set(key, { key, row, date, days, age: age > 0 && age < 100 ? age : null });
      break;
    }
  }
  return [...out.values()].sort((a, b) => a.days - b.days);
}

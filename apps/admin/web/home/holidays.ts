// Holidays the home picture can dress up for.
//
// Tsagaan Sar: the Mongolian calendar (Tögs Buyant) can start its year on another day than the Korean one, even a month
// later. Computed with that calendar's rules (S. Janson, "Tibetan calendar mathematics"); the same method gives the
// official days of 2020 to 2026, and the 2027-2035 days agree with
// qppstudio.net/global-holidays-observances/tsagaan-sar-mongolian-new-year.htm. The government confirms the day each
// year, so check it when the year comes.
// Seollal and Chuseok: 1/1 and 15/8 of the Korean lunar calendar (Unicode CLDR's "dangi" calendar, in every browser).
import type { HolidayId } from '../prefs/home';

const TSAGAAN_SAR = ['2027-02-07', '2028-02-26', '2029-02-14', '2030-02-03', '2031-02-22', '2032-02-12', '2033-01-31', '2034-02-19', '2035-02-09'];
const SEOLLAL = ['2027-02-07', '2028-01-27', '2029-02-13', '2030-02-03', '2031-01-23', '2032-02-11', '2033-01-31', '2034-02-19', '2035-02-08'];
const CHUSEOK = ['2027-09-15', '2028-10-03', '2029-09-22', '2030-09-12', '2031-10-01', '2032-09-19', '2033-09-08', '2034-09-27', '2035-09-16'];

export const HOLIDAYS: HolidayId[] = ['tsagaanSar', 'seollal', 'naadam', 'chuseok', 'christmas', 'newYear', 'birthday'];
const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
/** From `before` days before one of these days to `after` days after it. */
const near = (list: string[], day: string, before: number, after: number) => list.some((x) => { const d = Math.round((Date.parse(day) - Date.parse(x)) / 864e5); return d >= -before && d <= after; });
export const isBirthday = (v: unknown): v is string => typeof v === 'string' && /^(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/.test(v) && Number(v.slice(3)) <= new Date(2024, Number(v.slice(0, 2)), 0).getDate();

/** The holiday on this day (the wall clock where the team works). The person's own birthday goes first; where Tsagaan
 *  Sar and Seollal fall together, the one of the country the clock is in. */
export function holidayOn(day: Date, birthday?: string, korea = false): HolidayId | null {
  const d = iso(day), md = d.slice(5);
  // Someone born on 29 February celebrates on the 28th in other years
  const born = birthday === '02-29' && new Date(day.getFullYear(), 1, 29).getMonth() !== 1 ? '02-28' : birthday;
  if (isBirthday(birthday) && md === born) return 'birthday';
  const tsagaan = near(TSAGAAN_SAR, d, 0, 2), seollal = near(SEOLLAL, d, 1, 1);
  if (tsagaan && !(korea && seollal)) return 'tsagaanSar';
  if (seollal) return 'seollal';
  if (near(CHUSEOK, d, 1, 1)) return 'chuseok';
  if (md >= '07-11' && md <= '07-13') return 'naadam';
  if (md === '12-24' || md === '12-25') return 'christmas';
  if (md === '12-31' || md === '01-01' || md === '01-02') return 'newYear';
  return null;
}

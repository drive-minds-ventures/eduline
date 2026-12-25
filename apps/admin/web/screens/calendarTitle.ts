// The calendar's title in Mongolian: FullCalendar has no Mongolian locale, so it wrote "December 2026".
type Day = { year: number; month: number; day: number };
/** The shown dates: "2026 оны 12-р сарын 21 – 27". `end` is the last day shown. */
export function mnTitle({ start, end }: { start: Day; end?: Day | null }) {
  const day = (d: Day) => `${d.month + 1}-р сарын ${d.day}`;
  if (!end || (end.month === start.month && end.day === start.day)) return `${start.year} оны ${day(start)}`;
  if (end.year !== start.year) return `${start.year} оны ${day(start)} – ${end.year} оны ${day(end)}`;
  if (end.month !== start.month) return `${start.year} оны ${day(start)} – ${day(end)}`;
  return `${start.year} оны ${day(start)} – ${end.day}`;
}

/** The month view: "2026 оны 12-р сар". */
export const mnMonth = ({ date }: { date: Day }) => `${date.year} оны ${date.month + 1}-р сар`;

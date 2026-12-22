import type { TabArea } from '../prefs/nav';
import { usePrefs } from '../prefs/store';
import { inOrder } from './order';

/** A screen's tabs in the person's order and the one that opens first. `ids` are the tabs they may see, so a saved
 *  setting never adds one. `mine`: they changed something here. */
export function useTabs<T extends string>(area: TabArea, ids: T[]): { list: T[]; first: T | undefined; mine: boolean } {
  const p = usePrefs('nav')[0].tabs?.[area];
  const list = inOrder(ids, p?.order);
  const first = list.find((x) => x === p?.first) ?? list[0];
  return { list, first, mine: list.some((x, i) => x !== ids[i]) || first !== ids[0] };
}

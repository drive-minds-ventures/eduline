// Who may type a discount on a deal now (backend crm/discounts.go decides; this only shows it).
import { isManager } from '../shared/perms';
import { todayIn } from '../shared/dates';
import type { OrgSetting } from '@eduline/api';
import { useMe } from './lib';
import { useOrgSettings } from './rules';

export const DISCOUNT = 'UF_CRM_1795152770637';
export interface DiscountWindow { on: boolean; until: string }

const TEAM: Record<number, string> = { 3: 'surgalt', 5: 'd4mn', 7: 'd2mn', 9: 'd2kr' };

export const isOpen = (w: DiscountWindow | undefined, today: string) => !!w?.on && (!w.until || today <= w.until);

export interface DiscountDoor { open: boolean; may: boolean; setting?: OrgSetting; window?: DiscountWindow }

export function useDiscountDoor(categoryId: number): DiscountDoor {
  const me = useMe().data;
  const setting = useOrgSettings().data?.items.find((s) => s.key === `fees.discount.${TEAM[categoryId]}`);
  const window = setting?.value as DiscountWindow | undefined;
  const open = isOpen(window, todayIn('Asia/Seoul'));
  return { open, may: open || (!!me && isManager(me.persona)), setting, window };
}

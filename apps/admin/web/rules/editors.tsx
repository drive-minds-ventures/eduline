// Editors for settings with a shape of their own (orgset.Table): the setting's kind → how it reads in the list, and the
// form in its dialog. Numbers, switches, texts and choices need none (screens/Rules.tsx).
import type { ReactNode } from 'react';
import { SchoolInfoChange } from '../components/SchoolInfoParts';
import type { OrgSetting } from '@eduline/api';
import { DISCOUNT_EDITOR } from '../components/Discount';
import { MONEY_EDITORS } from './money';
import { OFFICE_EDITORS } from './officeEditors';
import { teamPages } from './teamPages';
import { alertKinds, studentSteps } from './messages';

export interface RuleEditor {
  /** The value in a line or two, for the list and the "now / new" question. */
  show: (value: unknown, lang: string) => ReactNode;
  /** The form. onChange gets the whole new value. */
  Form: (props: { setting: OrgSetting; value: unknown; onChange: (v: unknown) => void }) => ReactNode;
  wide?: boolean;
}

export const RULE_EDITORS: Record<string, RuleEditor> = {
  ...MONEY_EDITORS,
  ...OFFICE_EDITORS,
  alertKinds, studentSteps, team_pages: teamPages,
  get discount_window() { return DISCOUNT_EDITOR; }, // read late: Discount.tsx itself opens the rule dialog
};

/** How a kind of suggested change reads in Approvals; without one, before and after are listed key by key. */
export const CHANGE_VIEWS: Record<string, (props: { before: unknown; after: unknown; target: string }) => ReactNode> = {
  'school.info': SchoolInfoChange, 'school.info.admin': SchoolInfoChange,
};

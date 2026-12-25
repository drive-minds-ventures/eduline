// Editors for settings with a shape of their own (orgset.Table): the setting's kind → how it reads in the list, and the
// form in its dialog. Numbers, switches, texts and choices need none (screens/Rules.tsx).
import type { ReactNode } from 'react';
import { SchoolInfoChange } from '../components/SchoolInfoParts';
import type { OrgSetting } from '@eduline/api';

export interface RuleEditor {
  /** The value in a line or two, for the list and the "now / new" question. */
  show: (value: unknown, lang: string) => ReactNode;
  /** The form. onChange gets the whole new value. */
  Form: (props: { setting: OrgSetting; value: unknown; onChange: (v: unknown) => void }) => ReactNode;
  wide?: boolean;
}

export const RULE_EDITORS: Record<string, RuleEditor> = {};

/** How a kind of suggested change reads in Approvals; without one, before and after are listed key by key. */
export const CHANGE_VIEWS: Record<string, (props: { before: unknown; after: unknown; target: string }) => ReactNode> = {
  'school.info': SchoolInfoChange, 'school.info.admin': SchoolInfoChange,
};

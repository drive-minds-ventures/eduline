// The customer centre's data (backend crm/customers.go) and the small rules its screen goes by.
import { useQuery } from '@tanstack/react-query';
import type { Customer, CustomerAnswers, CustomerList, CustomerOptions } from '@eduline/api';
import { api, qs } from './api';
import type { CustomersText } from './customersText';

export type Side = 'mn' | 'kr';
export const SERVICES: Record<Side, CustomerAnswers['service'][]> = { mn: ['d2mn', 'd4mn', 'surgalt', 'unsure'], kr: ['college', 'bachelor', 'master', 'unsure'] };
export const GOALS: CustomerAnswers['goal'][] = ['school', 'any', 'other'];
export const EMPTY: CustomerAnswers = { service: '', goal: '', byWhen: '', note: '' };

/** The stages nobody has to use (their robots do nothing): a person in one says so, the rest just wait. */
export const PARKED = ['C1:PREPAYMENT_INVOICE', 'C1:EXECUTING'];

export interface Ending { outcome: '' | 'consult' | 'question'; team: string; consultantId: number; reason: string }
export const NO_ENDING: Ending = { outcome: '', team: '', consultantId: 0, reason: '' };

/** The team a service goes to: named after it in Mongolia; Seoul has one. */
export const teamFor = (service: string, options?: CustomerOptions) =>
  options?.teams.length === 1 ? options.teams[0].team : options?.teams.find((x) => x.team === service)?.team || '';

/** What is still missing before the talk can be ended; null when nothing is. */
export function endingGap(e: Ending): 'needTeam' | 'needConsultant' | 'needReason' | null {
  if (e.outcome === 'consult') return !e.team ? 'needTeam' : !e.consultantId ? 'needConsultant' : null;
  return e.outcome === 'question' && !e.reason ? 'needReason' : null;
}

export function waitText(minutes: number, x: CustomersText): string {
  if (minutes < 1) return x.now;
  return minutes < 60 ? x.min(minutes) : x.hour(Math.floor(minutes / 60));
}

/** The person in a list whose number ends the same way (8 digits: the country code may be written or not). */
export function samePhone(list: Customer[], phone: string): Customer | undefined {
  const end = phone.replace(/\D/g, '').slice(-8);
  return end.length < 8 ? undefined : list.find((c) => c.phone.replace(/\D/g, '').endsWith(end));
}

export function split(list: Customer[]) {
  return { waiting: list.filter((c) => !c.takenAt), mine: list.filter((c) => c.mine), others: list.filter((c) => c.takenAt && !c.mine) };
}

/** With the pages connected people write here themselves, so the list is asked for more often. */
export const useCustomers = (side: Side, social = false) => useQuery({ queryKey: ['customers', side], queryFn: () => api.get<CustomerList>(`/api/customers?${qs({ side })}`), refetchInterval: social ? 15_000 : 60_000 });
export const useCustomerOptions = (side: Side) => useQuery({ queryKey: ['customer-options', side], queryFn: () => api.get<CustomerOptions>(`/api/customers/options?${qs({ side })}`), staleTime: 60_000 });
export const useOldCustomers = (side: Side, q: string, enabled: boolean) => useQuery({
  queryKey: ['customers-old', side, q], enabled, queryFn: () => api.get<{ items: Customer[]; total: number }>(`/api/customers/old?${qs({ side, q })}`),
});

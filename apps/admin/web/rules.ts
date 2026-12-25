// What the company changes itself (backend platform/orgset): one list for every screen that goes by a setting.
import { useQuery } from '@tanstack/react-query';
import type { ChangeRequest, OrgSettings, OrgText } from '@eduline/api';
import { api } from './api';

export const useOrgSettings = () => useQuery({ queryKey: ['org-settings'], queryFn: () => api.get<OrgSettings>('/api/settings'), staleTime: 60_000 });

/** A setting's value now, or `fallback` until the list is here. */
export function useOrgSetting<T>(key: string, fallback: T): T {
  const x = useOrgSettings().data?.items.find((s) => s.key === key);
  return x ? (x.value as T) : fallback;
}

export const inLang = (x: OrgText, lang: string): string => (lang === 'mn' ? x.mn : (lang === 'ko' && x.ko) || x.en);

export const useChangeRequests = (enabled = true) => useQuery({ queryKey: ['change-requests'], queryFn: () => api.get<ChangeRequest[]>('/api/change-requests'), enabled, refetchInterval: 60_000 });

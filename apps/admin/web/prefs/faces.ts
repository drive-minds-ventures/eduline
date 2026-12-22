// Colleagues' avatars and statuses (GET /faces), and a lookup by name or Bitrix24 user for places that show a person.
import { useQuery } from '@tanstack/react-query';
import { api } from '../api';

export interface Face {
  accountId: string; name: string; bitrixUserId: number | null;
  avatar: { kind: 'photo' | 'emoji' | 'face'; value: string; ring?: string } | null;
  mood: { emoji: string; text: string; until?: string } | null;
}
export const useFaces = () => useQuery({ queryKey: ['faces'], queryFn: () => api.get<Face[]>('/api/faces'), staleTime: 60_000, refetchInterval: 180_000, retry: false });

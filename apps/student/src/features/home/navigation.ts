import { router } from 'expo-router';

/** Open the "coming soon" placeholder for screens that aren't built yet. */
export function openSoon(title: string) {
  router.push({ pathname: '/soon', params: { title } });
}

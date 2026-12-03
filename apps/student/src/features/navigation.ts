import { router, type Href } from 'expo-router';

/**
 * Go back if there is history, otherwise replace with `fallback`.
 * Use for every back button: screens can be the first in their stack after a reload,
 * a deep link or a `router.replace`, and a bare `router.back()` then throws GO_BACK errors.
 */
export function goBack(fallback: Href = '/') {
  if (router.canGoBack()) router.back();
  else router.replace(fallback);
}

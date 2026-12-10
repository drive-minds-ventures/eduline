import { Redirect } from 'expo-router';
import { Tabs } from 'expo-router/js-tabs';

import { useSession } from '@/state/session';
import { colors } from '@/theme';
import { GuardianTabBar, type GuardianTabKey } from '@/ui';

const routeToTab: Record<string, GuardianTabKey> = {
  index: 'home',
  progress: 'progress',
  content: 'content',
  profile: 'profile',
};
const tabToRoute = Object.fromEntries(Object.entries(routeToTab).map(([r, t]) => [t, r])) as Record<GuardianTabKey, string>;

/** Parents and guardians (Module 2): a read-only view of their children. Everyone else is sent away. */
export default function GuardianLayout() {
  const guardian = useSession((s) => s.guardian);
  const user = useSession((s) => s.user);
  if (user) return <Redirect href="/" />;
  if (!guardian) return <Redirect href="/welcome" />;

  return (
    <Tabs
      screenOptions={{ headerShown: false, sceneStyle: { backgroundColor: colors.background } }}
      tabBar={({ state, navigateToTab }) => (
        <GuardianTabBar
          active={routeToTab[state.routes[state.index].name] ?? 'none'}
          onPress={(tab) => {
            const route = state.routes.find((r) => r.name === tabToRoute[tab]);
            if (route) navigateToTab(route.key);
          }}
        />
      )}>
      <Tabs.Screen name="index" />
      <Tabs.Screen name="progress" />
      <Tabs.Screen name="content" />
      <Tabs.Screen name="profile" />
    </Tabs>
  );
}

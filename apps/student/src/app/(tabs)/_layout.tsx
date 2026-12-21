import { Redirect } from 'expo-router';
import { Tabs } from 'expo-router/js-tabs';
import { useEffect } from 'react';
import { AppState } from 'react-native';

import { chooseLabel } from '@/features/group';
import { useNotifications } from '@/features/notifications/notifications';
import { usePush } from '@/features/notifications/usePush';
import { useSession } from '@/state/session';
import { colors } from '@/theme';
import { TabBar, type TabKey } from '@/ui';

const routeToTab: Record<string, TabKey> = {
  index: 'home',
  choose: 'choose',
  journey: 'journey',
  chat: 'chat',
  profile: 'profile',
};
const tabToRoute = Object.fromEntries(Object.entries(routeToTab).map(([r, t]) => [t, r])) as Record<TabKey, string>;

export default function TabsLayout() {
  const user = useSession((s) => s.user);
  const guardian = useSession((s) => s.guardian);
  const refreshProfile = useSession((s) => s.refreshProfile);
  const chatUnread = useNotifications((s) => s.chat);
  const userId = user?.account ? user.id : null;
  usePush(userId);
  useEffect(() => {
    if (!userId) return;
    const sub = AppState.addEventListener('change', (s) => {
      if (s === 'active') void refreshProfile();
    });
    return () => sub.remove();
  }, [userId, refreshProfile]);
  if (guardian) return <Redirect href="/guardian" />;
  if (!user) return <Redirect href="/welcome" />;

  return (
    <Tabs
      screenOptions={{ headerShown: false, sceneStyle: { backgroundColor: colors.background } }}
      tabBar={({ state, navigateToTab }) => (
        <TabBar
          active={routeToTab[state.routes[state.index].name] ?? 'none'}
          onPress={(tab) => {
            const route = state.routes.find((r) => r.name === tabToRoute[tab]);
            if (route) navigateToTab(route.key);
          }}
          chooseLabel={chooseLabel(user.group)}
          chatBadge={chatUnread}
        />
      )}>
      <Tabs.Screen name="index" />
      <Tabs.Screen name="choose" />
      <Tabs.Screen name="journey" />
      <Tabs.Screen name="chat" />
      <Tabs.Screen name="profile" />
    </Tabs>
  );
}

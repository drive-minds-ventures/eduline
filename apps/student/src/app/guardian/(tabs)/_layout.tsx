import { Tabs } from "expo-router/js-tabs";
import { useEffect } from "react";

import { useGuardianTodo } from "@/features/guardian/todo";
import { NotificationPopup } from "@/features/notifications/NotificationPopup";
import { usePush } from "@/features/notifications/usePush";

import { useSession } from "@/state/session";
import { colors } from "@/theme";
import { GuardianTabBar, type GuardianTabKey } from "@/ui";

const routeToTab: Record<string, GuardianTabKey> = {
  index: "home",
  progress: "progress",
  content: "content",
  profile: "profile",
};
const tabToRoute = Object.fromEntries(
  Object.entries(routeToTab).map(([r, t]) => [t, r]),
) as Record<GuardianTabKey, string>;

/** The parent's four tabs. The guard is in guardian/_layout. */
export default function GuardianTabsLayout() {
  const guardian = useSession((s) => s.guardian);
  const todo = useGuardianTodo((s) => s.pending.length);
  const children = guardian?.children;
  // Pushes to a parent: a contract waiting for their signature, new posts. Tapping one opens it.
  usePush(guardian?.id ?? null, { chat: false, popup: true });
  useEffect(() => {
    if (children) void useGuardianTodo.getState().load(children);
  }, [children]);
  if (!guardian) return null;

  return (
    <>
      <Tabs
        screenOptions={{
          headerShown: false,
          sceneStyle: { backgroundColor: colors.background },
        }}
        tabBar={({ state, navigateToTab }) => (
          <GuardianTabBar
            progressBadge={todo}
            active={routeToTab[state.routes[state.index].name] ?? "none"}
            onPress={(tab) => {
              const route = state.routes.find(
                (r) => r.name === tabToRoute[tab],
              );
              if (route) navigateToTab(route.key);
            }}
          />
        )}
      >
        <Tabs.Screen name="index" />
        <Tabs.Screen name="progress" />
        <Tabs.Screen name="content" />
        <Tabs.Screen name="profile" />
      </Tabs>
      <NotificationPopup />
    </>
  );
}

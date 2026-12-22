// "Make it yours": one panel for everything a person can change. Big choices first; "More options" in each tab.
import { createContext, lazy, Suspense, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';
import { Skeleton } from '../components/ui';

export type CustomizeTab = 'look' | 'home' | 'nav' | 'data' | 'alerts' | 'fun' | 'share';
const Ctx = createContext<(tab?: CustomizeTab | null) => void>(() => {});
/** Opens the panel, on a tab: `const customize = useCustomize(); customize('home')`; null closes it. */
export const useCustomize = () => useContext(Ctx);
const Panel = lazy(() => import('./CustomizePanel'));

export function CustomizeProvider({ children }: { children: ReactNode }) {
  const [tab, setTab] = useState<CustomizeTab | null>(null);
  const open = useCallback((t: CustomizeTab | null = 'look') => setTab(t), []);
  const close = useCallback(() => setTab(null), []);
  const panel = useMemo(() => tab && <Suspense fallback={<div className="cz-loading"><Skeleton lines={3} /></div>}><Panel tab={tab} setTab={setTab} onClose={close} /></Suspense>, [tab, close]);
  return <Ctx.Provider value={open}>{children}{panel}</Ctx.Provider>;
}

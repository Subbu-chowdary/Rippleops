import { lazy, Suspense, useState } from "react";
import { Link, Navigate, Route, Routes } from "react-router-dom";

import { PageContainer } from "../ui";
import { AccountMenu } from "../shell/AccountMenu";
import { GraphSwitcher } from "../shell/GraphSwitcher";
import { ShellSlotsContext } from "../shell/ShellSlots";

const VoiceConsole = lazy(() => import("../../pages/VoiceConsole").then((m) => ({ default: m.VoiceConsole })));
const Memory = lazy(() => import("../../pages/Memory").then((m) => ({ default: m.Memory })));

/**
 * The app for people who only use voice (no console capability): one page to ask, hear the answer, see where it came
 * from and raise a work order. No sidebar, no knowledge, ingest or admin screens. Anything else under /app comes back
 * here; the server refuses those screens' data anyway.
 */
export function WorkerApp() {
  const [panel, setPanel] = useState<HTMLElement | null>(null);
  return (
    <ShellSlotsContext.Provider value={{ panel, sidebar: null }}>
    <div className="shell-root flex min-h-dvh flex-col text-fg">
      <a href="#main" className="sr-only z-50 rounded-md bg-surface px-3 py-2 text-sm font-semibold text-fg focus:not-sr-only focus:fixed focus:left-3 focus:top-3">
        Skip to content
      </a>
      <div ref={setPanel} className="shell-panel shell-panel-solo flex min-h-0 flex-1 flex-col">
      <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-hairline bg-canvas px-4 md:px-6">
        <Link to="/app" aria-label="RippleOps" className="flex items-center gap-2 text-base font-semibold tracking-tight text-fg">
          <span aria-hidden className="flex h-7 w-7 items-center justify-center rounded-md bg-blue text-sm font-bold text-on-accent">
            R
          </span>
          <span className="hidden sm:inline">RippleOps</span>
        </Link>
        <div className="ml-auto flex items-center gap-2">
          <GraphSwitcher />
          <AccountMenu />
        </div>
      </header>
      <main id="main" tabIndex={-1} className="min-w-0 flex-1 outline-none">
        {/* A boundary right here, so the page area shows a quiet placeholder while Ask loads, not a blank screen. */}
        <Suspense fallback={<div aria-busy="true" className="mx-auto mt-24 h-24 w-24 animate-pulse rounded-full bg-sunken" />}>
        <Routes>
          <Route index element={<VoiceConsole bare />} />
          {/* Ask has one page here; serve its console address directly instead of redirecting to a page still loading. */}
          <Route path="ask" element={<VoiceConsole bare />} />
          <Route
            path="memory"
            element={
              <PageContainer>
                <Memory />
              </PageContainer>
            }
          />
          <Route path="*" element={<Navigate to="/app" replace />} />
        </Routes>
        </Suspense>
      </main>
      </div>
    </div>
    </ShellSlotsContext.Provider>
  );
}

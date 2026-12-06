import { createContext, useContext } from "react";

/**
 * Two places in the frame that a page can draw into: the whole working panel (voice mode covers it, header and all) and
 * the sidebar below the navigation (Ask puts its conversations there when the sidebar is wide). Both are null when the
 * frame has no such place, and the page then draws them where it always did.
 */
export type ShellSlots = { panel: HTMLElement | null; sidebar: HTMLElement | null };

export const ShellSlotsContext = createContext<ShellSlots>({ panel: null, sidebar: null });

export function useShellSlots(): ShellSlots {
  return useContext(ShellSlotsContext);
}

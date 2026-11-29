import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

export type ThemePref = "light" | "dark" | "system";
type Effective = "light" | "dark";

const THEME_KEY = "rippleops.theme";
const LARGE_KEY = "rippleops.large";

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage can be blocked (private mode); the choice then lasts for this session only */
  }
}

function systemDark(): boolean {
  return typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches;
}

type ThemeCtx = {
  pref: ThemePref;
  effective: Effective;
  setPref: (p: ThemePref) => void;
  large: boolean;
  setLarge: (v: boolean) => void;
};

const Ctx = createContext<ThemeCtx | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [pref, setPrefState] = useState<ThemePref>(() => {
    const v = read(THEME_KEY);
    return v === "light" || v === "dark" ? v : "system";
  });
  const [large, setLargeState] = useState(() => read(LARGE_KEY) === "1");
  const [sysDark, setSysDark] = useState(systemDark);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const on = () => setSysDark(mq.matches);
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);

  const effective: Effective = pref === "system" ? (sysDark ? "dark" : "light") : pref;

  useEffect(() => {
    document.documentElement.dataset.theme = effective;
  }, [effective]);

  useEffect(() => {
    if (large) document.documentElement.dataset.large = "true";
    else delete document.documentElement.dataset.large;
  }, [large]);

  const setPref = useCallback((p: ThemePref) => {
    setPrefState(p);
    write(THEME_KEY, p);
  }, []);
  const setLarge = useCallback((v: boolean) => {
    setLargeState(v);
    write(LARGE_KEY, v ? "1" : "0");
  }, []);

  const value = useMemo(() => ({ pref, effective, setPref, large, setLarge }), [pref, effective, setPref, large, setLarge]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useTheme(): ThemeCtx {
  const v = useContext(Ctx);
  if (!v) throw new Error("useTheme must be used inside ThemeProvider");
  return v;
}

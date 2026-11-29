import { useEffect, useState } from "react";
import { useLocation } from "react-router-dom";
import { getClaimConflicts } from "../../lib/api";

/** Unresolved conflicts the user can act on. Refreshed on navigation and every minute; 0 when unavailable. */
export function useConflictCount(): number {
  const [count, setCount] = useState(0);
  const loc = useLocation();
  useEffect(() => {
    let alive = true;
    const load = () =>
      getClaimConflicts()
        .then((r) => alive && setCount((r.conflicts ?? []).filter((c) => (c.status ?? "unresolved") === "unresolved").length))
        .catch(() => alive && setCount(0));
    void load();
    const t = setInterval(load, 60_000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [loc.pathname]);
  return count;
}

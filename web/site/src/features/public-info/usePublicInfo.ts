import { useCallback, useEffect, useState } from "react";
import { getPublicInfo } from "./api";
import type { PublicInfo } from "./model";

export function usePublicInfo() {
  const [info, setInfo] = useState<PublicInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => {
    setLoading(true);
    setAttempt((value) => value + 1);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 12000);
    let active = true;
    getPublicInfo(controller.signal)
      .then((result) => {
        if (active) setInfo(result);
      })
      .catch(() => {
        if (active) window.addEventListener("online", retry, { once: true });
      })
      .finally(() => {
        window.clearTimeout(timeout);
        if (active) setLoading(false);
      });
    return () => {
      active = false;
      window.clearTimeout(timeout);
      window.removeEventListener("online", retry);
      controller.abort();
    };
  }, [attempt, retry]);
  return { info, loading, retry };
}

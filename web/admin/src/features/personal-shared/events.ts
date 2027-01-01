import { useEffect } from "react";

export type Selection = { target: string; lesson: string; date: string; label: string };

export function clearLessonSelection() {
  window.dispatchEvent(new Event("scheduler:discuss"));
}

export function discuss(detail: Selection) {
  window.dispatchEvent(new CustomEvent("scheduler:discuss", { detail }));
}

export function useRefresh(section: string, refresh: React.Dispatch<React.SetStateAction<number>>) {
  useEffect(() => {
    function receive(e: Event) {
      if ((e as CustomEvent<string[]>).detail.includes(section)) refresh((v) => v + 1);
    }
    window.addEventListener("scheduler:changed", receive);
    return () => window.removeEventListener("scheduler:changed", receive);
  }, [section, refresh]);
}

export function announceChanges(sections: string[]) {
  window.dispatchEvent(new CustomEvent("scheduler:changed", { detail: sections }));
}

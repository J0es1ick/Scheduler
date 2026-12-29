import { translate } from "../../i18n";
import { useRefresh } from "../personal-shared/events";
import { useEffect, useState } from "react";
import { request, shiftDate, type Schedule, type Target } from "../personal-shared/api";
import { type Note } from "../personal-notes/Notes";

export function usePersonalSchedule(target: Target, date: string) {
  const [notes, setNotes] = useState<Note[]>([]);
  const [notesError, setNotesError] = useState(false);
  const [revision, setRevision] = useState(0);
  useRefresh("schedule", setRevision);
  useRefresh("notes", setRevision);
  useEffect(() => {
    const refresh = () => setRevision((n) => n + 1);
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, []);
  const key = `${date}:${revision}`;
  useEffect(() => {
    let active = true;
    void request<Note[]>("notes")
      .then((items) => {
        if (active) {
          setNotes(items);
          setNotesError(false);
        }
      })
      .catch(() => {
        if (active) setNotesError(true);
      });
    return () => {
      active = false;
    };
  }, [revision]);
  const [loaded, setLoaded] = useState<{
    key: string;
    date: string;
    data?: Schedule;
    error?: string;
  }>();
  useEffect(() => {
    let active = true;
    void request<Schedule>(
      `schedule?${new URLSearchParams({ target: target.id, from: date, to: shiftDate(date, 6) })}`,
    )
      .then((data) => {
        if (active) setLoaded({ key, date, data });
      })
      .catch((error) => {
        if (active)
          setLoaded((previous) => ({
            key,
            date,
            data: previous?.date === date ? previous.data : undefined,
            error: error instanceof Error ? error.message : translate("Расписание недоступно"),
          }));
      });
    return () => {
      active = false;
    };
  }, [target.id, date, key]);
  const current = loaded?.date === date ? loaded : undefined;
  const loading = loaded?.key !== key;

  function refresh() {
    setRevision((value) => value + 1);
  }

  return { notes, notesError, current, loading, revision, refresh };
}

import { request } from "./client";
import type { EditorSchedule, EditorLesson, LessonMutationPayload } from "../model";

export const editor = {
  editorSchedule: (groupID: string) =>
    request<EditorSchedule>(
      `/api/editor/schedule?group=${encodeURIComponent(groupID)}`,
    ),
  previewEditorLesson: (
    lesson: LessonMutationPayload,
    from: string,
    days = 112,
    lessonID?: string,
  ) =>
    request<{ dates: string[] }>("/api/editor/preview", {
      method: "POST",
      body: JSON.stringify({ lesson, from, days, lesson_id: lessonID }),
    }),
  editorCalendar: (group: string, from: string, days: number) =>
    request<{ content: string }>(
      `/api/editor/calendar?${new URLSearchParams({ group, from, days: String(days) })}`,
    ),
  createEditorLesson: (lesson: LessonMutationPayload) =>
    request<{ id: string }>("/api/editor/lessons", {
      method: "POST",
      body: JSON.stringify(lesson),
    }),
  updateEditorLesson: (id: string, lesson: LessonMutationPayload) =>
    request<{ id: string }>(`/api/editor/lessons/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(lesson),
    }),
  deleteEditorLesson: (
    lesson: Pick<EditorLesson, "id" | "updated_at" | "subject" | "group_id">,
  ) =>
    request<void>(`/api/editor/lessons/${encodeURIComponent(lesson.id)}`, {
      method: "DELETE",
      body: JSON.stringify({
        expected_updated_at: lesson.updated_at,
        subject: lesson.subject,
        group_id: lesson.group_id,
      }),
    }),
  restoreEditorLesson: (lesson: EditorLesson) =>
    request<{ status: string }>(
      `/api/editor/lessons/${encodeURIComponent(lesson.id)}/restore`,
      {
        method: "POST",
        body: JSON.stringify({ expected_updated_at: lesson.updated_at }),
      },
    ),
};

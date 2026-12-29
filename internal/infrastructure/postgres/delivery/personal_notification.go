package delivery

import (
	"context"
	"time"
)

func (r *NotificationRepository) PersonalNotification(ctx context.Context, userID, groupID, body string) (string, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM personal_schedule_overrides o JOIN users u ON u.id=o.user_id WHERE u.id=$1 AND o.role=u.role AND o.target_id=CASE WHEN u.role='teacher' THEN u.teacher_id ELSE $2 END AND (o.valid_to>=$3::date OR o.needs_review))`, userID, groupID, time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly))
	if err != nil {
		return "", err
	}
	if !exists {
		return body, nil
	}
	var pending bool
	err = r.db.GetContext(ctx, &pending, `SELECT EXISTS(SELECT 1 FROM personal_schedule_overrides o JOIN users u ON u.id=o.user_id WHERE u.id=$1 AND o.role=u.role AND o.target_id=CASE WHEN u.role='teacher' THEN u.teacher_id ELSE $2 END AND o.needs_review)`, userID, groupID)
	if err != nil {
		return "", err
	}
	if pending {
		return body + "\n\nВуз обновил расписание. Зайдите в «Личное расписание» через кнопку «Расписание», чтобы согласовать ваши правки: перенести их на занятия в тех же слотах или сбросить. До подтверждения эти правки не применяются.", nil
	}
	return "Вуз обновил расписание. Ваши личные правки сохранены. Актуальное расписание: /today или /week.", nil
}

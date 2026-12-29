package assistant

import "context"

const DisabledMessage = "Scheduler AI сейчас выключен. Расписание и ручное редактирование остаются доступны."

func (e *Engine) Enabled(ctx context.Context, surface string) bool {
	if e == nil || e.Store == nil {
		return false
	}
	enabled, err := e.Store.Enabled(ctx, surface)
	return err == nil && enabled
}

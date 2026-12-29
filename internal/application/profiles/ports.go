package profiles

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type ChatProfileStore interface {
	Delete(ctx context.Context, chatID string) error
	Get(ctx context.Context, chatID string) (*domain.ChatScheduleProfile, error)
	SetScheduleView(ctx context.Context, chatID string, format domain.ScheduleViewFormat) error
	Upsert(ctx context.Context, chatID string, title string, groupID string, configuredBy string) error
}

type UserStore interface {
	CreateUser(ctx context.Context, id, username string, isAdmin bool) (string, error)
	EnqueuePrivacyDeletion(ctx context.Context, id string) (string, error)
	ExportUserData(ctx context.Context, id string) (*domain.UserDataExport, error)
	GetTeacher(ctx context.Context, id string) (*domain.Teacher, error)
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
	MarkMenuConfigured(ctx context.Context, userID, fingerprint string) error
	MarkServiceUpdatesPrompt(ctx context.Context, userID string) error
	SaveNotificationPreferences(ctx context.Context, userID string, p domain.NotificationPreferences) error
	SetDailySchedule(ctx context.Context, userID string, enabled bool, clock string) error
	SetDailySetup(ctx context.Context, userID, step string) error
	SetDefaultGroup(ctx context.Context, userID, groupID string) error
	SetLessonReminder(ctx context.Context, userID string, enabled bool, minutes int) error
	SetNotificationsEnabled(ctx context.Context, userID string, enabled bool) error
	SetQuietHours(ctx context.Context, userID string, enabled bool, start string, end string) error
	SetRole(ctx context.Context, userID string, role domain.UserRole) error
	SetSearchScheduleView(ctx context.Context, userID string, format domain.ScheduleViewFormat) error
	SetServiceUpdates(ctx context.Context, userID string, enabled bool, promptKey string) (bool, error)
	SetTeacher(ctx context.Context, userID, universityID, name string) error
	SetTeacherView(ctx context.Context, userID string, format domain.ScheduleViewFormat) error
	UpdateUsername(ctx context.Context, id, username string) error
}

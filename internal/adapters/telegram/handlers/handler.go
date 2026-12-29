package handlers

import (
	"context"
	"sync"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/state"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

const handlerTimeout = 15 * time.Second

func reqCtx(chats ...tele.Context) (context.Context, context.CancelFunc) {
	ctx := context.Background()
	if len(chats) != 0 {
		ctx = localization.WithLanguage(ctx, string(localization.Telegram(chats[0])))
	}
	return context.WithTimeout(ctx, handlerTimeout)
}

type LanguagePreferences interface {
	SetLanguage(ctx context.Context, userID, language string) error
}
type Handler struct {
	Languages             LanguagePreferences
	AI                    *assistant.Engine
	Assistant             dialogue.Parser
	UpdatesService        serviceUpdatesService
	ProfileService        scheduleProfileService
	ScheduleService       scheduleService
	TimeSlotService       timeSlotService
	StateManager          *state.Manager
	UniversityService     universityService
	UserService           userService
	GroupService          groupService
	SubscriptionService   subscriptionService
	SupportRequestService supportService
	MetricsService        metricsService
	ChatProfileService    chatProfileService
	TelegramLimiter       *telegramlimit.Limiter
	AdminPublicURL        string
	ProjectURL            string
	scheduleMessagesMu    sync.Mutex
	scheduleMessages      map[string]trackedScheduleMessages
}

type scheduleProfileService interface {
	GetTeacher(context.Context, string) (*domain.Teacher, error)
	SetTeacher(context.Context, string, string, string) error
	SetRole(context.Context, string, domain.UserRole) error
	SetTeacherView(context.Context, string, domain.ScheduleViewFormat) error
	SetDailySchedule(context.Context, string, bool, string) error
	SetDailySetup(context.Context, string, string) error
}

type trackedScheduleMessages struct {
	IDs       []int
	CreatedAt time.Time
}

type universityService interface {
	GetAll(context.Context) ([]domain.University, error)
	GetByID(context.Context, string) (*domain.University, error)
	GetSourceFreshness(context.Context, string) (*domain.SourceFreshness, error)
}

type chatProfileService interface {
	Set(context.Context, string, string, string, string) error
	Get(context.Context, string) (*domain.ChatScheduleProfile, error)
	Delete(context.Context, string) error
	SetScheduleView(context.Context, string, domain.ScheduleViewFormat) error
}

type userService interface {
	RegisterOrGetUser(context.Context, string, string) (*domain.User, error)
	GetUser(context.Context, string) (*domain.User, error)
	IsAdmin(context.Context, string) (bool, error)
	MarkTelegramMenuConfigured(context.Context, string, string) error
	SetDefaultGroup(context.Context, string, string) error
	SetNotificationsEnabled(context.Context, string, bool) error
	SetLessonReminder(context.Context, string, bool, int) error
	SetQuietHours(context.Context, string, bool, string, string) error
	SetSearchScheduleView(context.Context, string, domain.ScheduleViewFormat) error
	ExportData(context.Context, string) (*domain.UserDataExport, error)
	RequestOwnDataDeletion(context.Context, string) error
}

type groupService interface {
	GetGroupByID(context.Context, string) (*domain.Group, error)
	GetGroupByName(context.Context, string, string) (*domain.Group, error)
	FindActiveByName(context.Context, string, string) ([]domain.Group, error)
	GetActiveGroupByToken(context.Context, string) (*domain.Group, error)
}

type scheduleService interface {
	GetScheduleForGroupRange(context.Context, string, time.Time, time.Time) (map[time.Time][]domain.Lesson, error)
	GetScheduleForTeacherRange(context.Context, string, string, time.Time, time.Time) (map[time.Time][]domain.Lesson, error)
	GetScheduleForRoomRange(context.Context, string, string, time.Time, time.Time) (map[time.Time][]domain.Lesson, error)
	FindTeachers(context.Context, string, string) ([]string, error)
}

type timeSlotService interface {
	GetTimeSlots(context.Context, string, time.Time, time.Time) ([]domain.LessonTimeSlot, error)
}

type subscriptionService interface {
	GetGroupSubscriptions(context.Context, string) ([]domain.GroupSubscription, error)
	Subscribe(context.Context, string, string, string) error
	SubscribeAndSetDefault(context.Context, string, string) error
	SetDefaultGroup(context.Context, string, string) error
	UnsubscribeAndSelectDefault(context.Context, string, string) (string, error)
	SetGroupScheduleView(context.Context, string, string, domain.ScheduleViewFormat) error
	SetGroupSubgroup(context.Context, string, string, int) error
}

type supportService interface {
	Submit(ctx context.Context, userID, requestType, details string) (string, error)
}

type metricsService interface {
	Get(context.Context) (*domain.ServiceMetrics, error)
}

type Dependencies struct {
	Schedule interface {
		scheduleService
		timeSlotService
	}
	Users interface {
		userService
		scheduleProfileService
		serviceUpdatesService
	}
	Groups         groupService
	Universities   universityService
	State          *state.Manager
	Subscriptions  subscriptionService
	Support        supportService
	Metrics        metricsService
	Chats          chatProfileService
	Limiter        *telegramlimit.Limiter
	AdminPublicURL string
	ProjectURL     string
}

func NewHandler(deps Dependencies) *Handler {
	return &Handler{
		ProfileService:        deps.Users,
		UpdatesService:        deps.Users,
		ScheduleService:       deps.Schedule,
		TimeSlotService:       deps.Schedule,
		StateManager:          deps.State,
		UniversityService:     deps.Universities,
		UserService:           deps.Users,
		GroupService:          deps.Groups,
		SubscriptionService:   deps.Subscriptions,
		SupportRequestService: deps.Support,
		MetricsService:        deps.Metrics,
		ChatProfileService:    deps.Chats,
		TelegramLimiter:       deps.Limiter,
		AdminPublicURL:        deps.AdminPublicURL,
		ProjectURL:            deps.ProjectURL,
	}
}

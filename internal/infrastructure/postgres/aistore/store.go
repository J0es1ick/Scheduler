package aistore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/channels"
)

type reader struct{ db sqlx.QueryerContext }

type Store struct {
	reader
	pool *sqlx.DB
}

var _ conversation.Store = (*Store)(nil)

func New(db *sqlx.DB) *Store {
	return &Store{reader: reader{db: db}, pool: db}
}

func (s *Store) Services(channel string) conversation.Services {
	scope := channels.NewScope(s.pool, channel)
	universities := catalog.NewUniversityService(postgres.NewUniversityRepository(s.pool))
	universities.Scope = scope
	return conversation.Services{
		Scope:        scope,
		Schedule:     postgres.NewScheduleService(s.pool, scope),
		Groups:       postgres.NewGroupRepository(s.pool),
		Universities: universities,
	}
}

const stateQuery = `SELECT a.id::text AS id,a.owner_id AS owner,u.role,COALESCE(CASE WHEN u.role='teacher' THEN u.teacher_id ELSE u.default_group_id END,'') AS target,
 COALESCE(CASE WHEN u.role='teacher' THEN t.university_id ELSE g.university_id END,'') AS university,a.revision,a.training_consent AS consent,c.version AS settingsversion,
 c.enabled AND CASE $3::text WHEN 'telegram' THEN c.telegram_enabled WHEN 'mini' THEN c.mini_enabled WHEN 'max' THEN c.max_enabled ELSE FALSE END AS enabled,
 md5(jsonb_build_array(u.role,u.teacher_id,u.default_group_id,u.daily_time,u.daily_enabled,u.reminder_enabled,u.reminder_minutes,u.daily_day_offset,u.daily_weekdays,u.daily_skip_empty,u.notifications_paused_until,u.quiet_hours_enabled,u.quiet_hours_start,u.quiet_hours_end,m.version,
 (SELECT to_jsonb(d) FROM max_delivery_settings d WHERE d.max_id=a.max_id),
 (SELECT jsonb_agg(jsonb_build_array(s.object_id,s.subgroup) ORDER BY s.id) FROM subscriptions s WHERE s.user_id=u.id),
 (SELECT jsonb_agg(jsonb_build_array(o.id,o.version,o.needs_review) ORDER BY o.id) FROM personal_schedule_overrides o WHERE o.user_id=u.id),
 (SELECT jsonb_agg(jsonb_build_array(n.id,n.version) ORDER BY n.id) FROM personal_notes n WHERE n.user_id=u.id))::text) AS stamp
 FROM scheduler_accounts a JOIN users u ON u.id=a.owner_id CROSS JOIN ai_settings c JOIN messenger_settings m ON m.channel=$1 AND m.enabled
 LEFT JOIN groups g ON g.id=u.default_group_id LEFT JOIN teachers t ON t.id=u.teacher_id
 WHERE NOT u.bot_blocked AND CASE WHEN $1='max' THEN a.max_id::text=$2 ELSE a.owner_id=$2 END`

func (s *Store) Account(ctx context.Context, identity conversation.Identity) (conversation.Account, error) {
	var account conversation.Account
	err := s.pool.GetContext(ctx, &account, stateQuery, identity.Channel, identity.User, identity.Surface)
	return account, err
}

func (s *Store) LoadState(ctx context.Context, accountID, surface string, now time.Time) (conversation.State, error) {
	var state conversation.State
	err := s.pool.GetContext(ctx, &state.Memory, `SELECT memory FROM ai_dialogs WHERE account_id=$1 AND expires_at>$2`, accountID, now)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return conversation.State{}, err
	}
	err = s.pool.QueryRowxContext(ctx, `SELECT ticket::text,proposal FROM ai_pending WHERE account_id=$1 AND surface=$2 AND expires_at>$3`, accountID, surface, now).Scan(&state.Ticket, &state.Proposal)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return conversation.State{}, err
	}
	return state, nil
}

func (r reader) Receipt(ctx context.Context, accountID, surface, requestID string, now time.Time) ([]byte, error) {
	var raw []byte
	err := sqlx.GetContext(ctx, r.db, &raw, "SELECT result FROM ai_receipts WHERE account_id=$1 AND surface=$2 AND request_id=$3 AND expires_at>$4", accountID, surface, requestID, now)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return raw, err
}

func (r reader) CatalogContains(ctx context.Context, channel, university string) (bool, error) {
	var allowed bool
	err := sqlx.GetContext(ctx, r.db, &allowed, "SELECT EXISTS(SELECT 1 FROM messenger_catalog WHERE university_id=$1 AND channel=$2)", university, channel)
	return allowed, err
}

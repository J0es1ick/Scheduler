package aistore

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	support "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/support"
)

func (x *transaction) Apply(ctx context.Context, p conversation.Proposal, prepared *scheduling.PreparedChange, note *domain.PersonalNote) error {
	tx := x.tx
	owner := x.account.Owner
	if p.Consent != nil {
		_, err := tx.ExecContext(ctx, "UPDATE scheduler_accounts SET training_consent=$2 WHERE id=$1", x.account.ID, *p.Consent)
		return err
	}
	if p.University == "" {
		return dialogue.ErrInvalid
	}
	var valid bool
	if err := tx.GetContext(ctx, &valid, `SELECT EXISTS(SELECT 1 FROM messenger_catalog mc JOIN universities u ON u.id=mc.university_id WHERE u.is_active AND mc.channel=$1 AND u.id=$2)`, x.identity.Channel, p.University); err != nil {
		return err
	}
	if !valid {
		return domain.ErrPersonalConflict
	}
	if p.Change != nil || p.Note != nil || p.Teacher != "" || p.Support != "" {
		if err := postgres.CheckPersonalPublication(ctx, tx, p.University, p.Publication); err != nil {
			return err
		}
	}
	if p.Support != "" {
		return support.CreateTx(ctx, tx, uuid.NewString(), owner, domain.SupportRequestUpdateExisting, p.Support)
	}
	if p.Teacher != "" {
		var id string
		if err := tx.GetContext(ctx, &id, `INSERT INTO teachers(id,university_id,name,name_key) VALUES($1,$2,$3,$4) ON CONFLICT(university_id,name_key) DO UPDATE SET name=EXCLUDED.name RETURNING id`, uuid.NewString(), p.University, p.Teacher, searchtext.TokenKey(p.Teacher)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET role='teacher',teacher_id=$2,updated_at=now() WHERE id=$1", owner, id); err != nil {
			return err
		}
	}
	if p.Group != "" {
		if !p.Primary && x.account.Role != "student" {
			return dialogue.ErrInvalid
		}
		if err := tx.GetContext(ctx, &valid, "SELECT is_active AND university_id=$2 FROM groups WHERE id=$1", p.Group, p.University); err != nil {
			return err
		}
		if !valid {
			return domain.ErrPersonalConflict
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO subscriptions(id,user_id,object_type,object_id) VALUES($1,$2,'group',$3) ON CONFLICT DO NOTHING`, uuid.NewString(), owner, p.Group); err != nil {
			return err
		}
		if p.Primary {
			if _, err := tx.ExecContext(ctx, "UPDATE users SET role='student',default_group_id=$2,updated_at=now() WHERE id=$1", owner, p.Group); err != nil {
				return err
			}
		}
	}
	if p.Subgroup != nil {
		if x.account.Role != "student" {
			return dialogue.ErrInvalid
		}
		if err := one(ctx, tx, "UPDATE subscriptions SET subgroup=$3,updated_at=now() WHERE user_id=$1 AND object_id=$2 AND object_type='group'", owner, x.account.Target, *p.Subgroup); err != nil {
			return err
		}
	}
	if p.Daily != nil || p.Reminder != nil {
		if x.identity.Channel == "max" {
			if err := one(ctx, tx, `
		UPDATE max_delivery_settings
		SET daily_time = CASE WHEN $2::text IS NULL THEN daily_time ELSE NULLIF($2,'')::time END,
		    reminder_minutes = CASE WHEN $3::int IS NULL THEN reminder_minutes ELSE NULLIF($3,0) END,
		    since_at = clock_timestamp()
		WHERE max_id = $1`, x.identity.User, p.Daily, p.Reminder); err != nil {
				return err
			}
		} else {
			if err := one(ctx, tx, `
		UPDATE users
		SET daily_enabled = COALESCE($2::text<>'',daily_enabled),
		    daily_time = COALESCE(NULLIF($2,'')::time,daily_time),
		    daily_setup = CASE WHEN $2 IS NULL THEN daily_setup ELSE 'done' END,
		    reminder_enabled = COALESCE($3::int>0,reminder_enabled),
		    reminder_minutes = COALESCE(NULLIF($3,0),reminder_minutes),
		    updated_at = NOW()
		WHERE id = $1`, owner, p.Daily, p.Reminder); err != nil {
				return err
			}
		}
	}
	if c := p.Change; c != nil {
		if p.RemoveChange {
			if err := one(ctx, tx, "DELETE FROM personal_schedule_overrides WHERE user_id=$1 AND id=$2 AND version=$3", owner, c.ID, c.Version); err != nil {
				return err
			}
		} else if _, err := postgres.SaveChangeTx(ctx, tx, prepared.PersonalOverride, c.Version, p.Publication); err != nil {
			return err
		}
	}
	if n := p.Note; n != nil {
		if p.RemoveNote {
			return one(ctx, tx, "DELETE FROM personal_notes WHERE user_id=$1 AND id=$2 AND version=$3", owner, n.ID, n.Version)
		}
		_, err := postgres.SaveNoteTx(ctx, tx, *note, n.Version, n.Rebind)
		return err
	}
	return nil
}

func one(ctx context.Context, tx *sqlx.Tx, query string, args ...any) error {
	r, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n != 1 {
		return domain.ErrPersonalConflict
	}
	return err
}

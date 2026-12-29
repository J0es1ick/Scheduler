package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

func permissions(ctx context.Context, db sqlx.QueryerContext, user backoffice.AdminIdentity) (backoffice.AIRights, error) {
	if user.Role == "owner" {
		return backoffice.AIRights{Stats: true, Examples: true, Dictionary: true}, nil
	}
	var rights backoffice.AIRights
	err := sqlx.GetContext(ctx, db, &rights, `SELECT p.stats,p.examples,p.dictionary FROM ai_permissions p JOIN users u ON u.id=p.user_id AND u.is_admin WHERE p.user_id=$1`, user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return rights, nil
	}
	return rights, err
}

func (s *Store) AIOverview(ctx context.Context, user backoffice.AdminIdentity) (map[string]any, bool, error) {
	db := s.db
	rights, err := permissions(ctx, db, user)
	if err != nil {
		return nil, false, err
	}
	data := map[string]any{"rights": rights}
	sections := map[string]string{}
	if rights.Stats {
		sections["runs"] = "SELECT id,version,status,created_at,finished_at,reason,metrics,active,invalidated,published_at FROM ai_runs ORDER BY active DESC,created_at DESC LIMIT 25"
		sections["settings"] = `SELECT enabled, telegram_enabled, max_enabled, mini_enabled, auto_training, threshold, interval_days, version,
			(SELECT enabled FROM messenger_settings WHERE channel='telegram') AS telegram_available,
			(SELECT enabled FROM messenger_settings WHERE channel='max') AS max_available FROM ai_settings`

	}
	if rights.Examples {
		sections["examples"] = "SELECT id,phrase,reason,labels FROM ai_examples ORDER BY labels IS NOT NULL,created_at LIMIT 100"
	}
	if rights.Dictionary {
		sections["dictionary"] = `SELECT alias,value,kind,'' AS university_id FROM ai_dictionary
			UNION ALL SELECT alias,value,'subject',university_id FROM ai_subject_aliases ORDER BY alias,university_id`
		sections["universities"] = "SELECT id,name FROM universities ORDER BY name,id"
	}
	if user.Role == "owner" {
		sections["admins"] = `SELECT id,coalesce(username,id) AS name,coalesce(stats,false) AS stats,coalesce(examples,false) AS examples,coalesce(dictionary,false) AS dictionary FROM users LEFT JOIN ai_permissions ON user_id=id WHERE is_admin AND admin_role<>'owner' ORDER BY id`
	}
	for k, query := range sections {
		var raw []byte
		if err = db.GetContext(ctx, &raw, "SELECT coalesce(json_agg(t),'[]') FROM ("+query+") AS t"); err != nil {
			return nil, false, err
		}
		data[k] = json.RawMessage(raw)
	}
	return data, rights.Stats, nil
}

func (s *Store) ComparisonVersion(ctx context.Context, id string) (string, error) {
	var version string
	err := s.db.GetContext(ctx, &version, "SELECT version FROM ai_runs WHERE id=$1 AND NOT invalidated AND status IN ('verified','failed')", id)
	return version, err
}

func (s *Store) ManageAI(ctx context.Context, user backoffice.AdminIdentity, in backoffice.AIRequest) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rights, err := permissions(ctx, tx, user)
	if err != nil {
		return err
	}
	owner := user.Role == "owner"
	var result sql.Result
	switch {
	case owner && (in.Action == "settings" || in.Action == "toggle"):
		if !in.ValidSettings() {
			return backoffice.ErrAISettings
		}
		result, err = updateSettings(ctx, tx, in)
		if in.Action == "toggle" {
			in.ID = in.Surface + ":off"
			if *in.Enabled {
				in.ID = in.Surface + ":on"
			}
		}
	case owner && in.Action == "permissions":
		result, err = tx.ExecContext(ctx, `INSERT INTO ai_permissions(user_id,examples,dictionary,stats) SELECT id,$2,$3,$4 FROM users WHERE id=$1 AND is_admin AND admin_role<>'owner' ON CONFLICT(user_id) DO UPDATE SET examples=$2,dictionary=$3,stats=$4`, in.ID, in.Rights.Examples, in.Rights.Dictionary, in.Rights.Stats)
	case owner && in.Action == "train":
		result, err = tx.ExecContext(ctx, "INSERT INTO ai_runs(reason) VALUES('manual') ON CONFLICT DO NOTHING")
	case owner && (in.Action == "publish" || in.Action == "rollback"):
		if _, err = tx.ExecContext(ctx, "UPDATE ai_runs SET active=false WHERE active"); err == nil {
			result, err = tx.ExecContext(ctx, `UPDATE ai_runs SET active=true,published_at=NOW() WHERE id=$1 AND NOT invalidated AND status='verified'
 AND (published_at IS NOT NULL OR $2='publish')
 AND (metrics->>'simple')::numeric BETWEEN 0.95 AND 1
 AND (metrics->>'combined')::numeric BETWEEN 0.90 AND 1
 AND (metrics->>'top3')::numeric BETWEEN 0.95 AND 1
 AND (metrics->>'critical')::int=0
 AND (metrics->>'read_only')::int>0 AND (metrics->>'read_checked')::int=(metrics->>'read_only')::int
 AND (metrics->>'simple_count')::int>0 AND (metrics->>'combined_count')::int>0
 AND (metrics->>'critical_count')::int>0 AND (metrics->>'group_count')::int>0
 AND version ~ '^[0-9a-f]{64}$'`, in.ID, in.Action)
		}
	case rights.Examples && in.Action == "reject":
		result, err = tx.ExecContext(ctx, "DELETE FROM ai_examples WHERE id=$1", in.ID)
	case rights.Examples && in.Action == "approve" && backoffice.ValidLabel(in.Value):
		result, err = tx.ExecContext(ctx, "UPDATE ai_examples SET labels=jsonb_build_object('label',$2::text) WHERE id=$1 AND labels IS NULL", in.ID, in.Value)
	case rights.Dictionary && in.Action == "alias" && in.Kind == "subject" && in.University != "" && searchtext.TokenKey(in.ID) != "" && strings.TrimSpace(in.Value) != "" && len([]rune(searchtext.TokenKey(in.ID))) <= 100 && len([]rune(strings.TrimSpace(in.Value))) <= 512:
		result, err = tx.ExecContext(ctx, `INSERT INTO ai_subject_aliases(university_id,alias,value)
			SELECT id,$2,$3 FROM universities WHERE id=$1
			ON CONFLICT(university_id,alias) DO UPDATE SET value=excluded.value`, in.University, searchtext.TokenKey(in.ID), strings.TrimSpace(in.Value))
	case rights.Dictionary && in.Action == "remove_alias" && in.University != "":
		result, err = tx.ExecContext(ctx, "DELETE FROM ai_subject_aliases WHERE university_id=$1 AND alias=$2", in.University, in.ID)
	case rights.Dictionary && in.University == "" && (in.Kind == "subject" || in.Kind == "university") && in.Action == "alias" && strings.TrimSpace(in.Value) != "" && searchtext.Normalize(in.ID) != "":
		result, err = tx.ExecContext(ctx, "INSERT INTO ai_dictionary(alias,value,kind) VALUES($1,$2,$3) ON CONFLICT(alias) DO UPDATE SET value=$2,kind=$3", searchtext.Normalize(in.ID), strings.TrimSpace(in.Value), in.Kind)
	case rights.Dictionary && in.Action == "remove_alias" && in.University == "":
		result, err = tx.ExecContext(ctx, "DELETE FROM ai_dictionary WHERE alias=$1", in.ID)
	default:
		return backoffice.ErrForbidden
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		if in.Action == "toggle" || in.Action == "settings" {
			return backoffice.ErrAIStaleSettings
		}
		return backoffice.ErrAIConflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO ai_events(actor,action,object_id) VALUES($1,$2,$3)", user.ID, in.Action, in.ID); err != nil {
		return err
	}
	return tx.Commit()
}

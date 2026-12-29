package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func (s *Store) ParserSnapshotPreview(ctx context.Context, snapshotID string) (*backoffice.SnapshotPreview, error) {
	repo := postgres.NewParserSnapshotRepository(s.db)
	candidate, err := repo.Get(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if candidate == nil {
		return nil, backoffice.ErrNotFound
	}

	current, currentID, err := s.currentParserSnapshot(ctx, repo, candidate.DataSourceID)
	if err != nil {
		return nil, err
	}
	preview := backoffice.BuildSnapshotPreview(candidate, current)
	preview.CurrentSnapshotID = currentID
	var live struct {
		Name        string `db:"name"`
		FullName    string `db:"full_name"`
		ScheduleURL string `db:"schedule_url"`
		Timezone    string `db:"timezone"`
		Locale      string `db:"locale"`
		SourceID    string `db:"source_id"`
	}
	if err = s.db.GetContext(ctx, &live, `SELECT u.name, u.full_name, u.schedule_url, u.timezone, u.locale,
 COALESCE((SELECT id FROM data_sources WHERE university_id=u.id AND lifecycle_status='active' ORDER BY id LIMIT 1),'') AS source_id
 FROM universities u JOIN data_sources ds ON ds.university_id=u.id WHERE ds.id=$1`, candidate.DataSourceID); err != nil {
		return nil, err
	}
	preview.CurrentDataSourceID = live.SourceID
	preview.CurrentInstitution = domain.SnapshotInstitutionMetadata{Name: live.Name, FullName: live.FullName, ScheduleURL: live.ScheduleURL, Timezone: live.Timezone, Locale: live.Locale}
	preview.CandidateInstitution = preview.CurrentInstitution
	if candidate.Payload.Metadata != nil {
		proposed := candidate.Payload.Metadata.Institution
		if proposed.Name != "" {
			preview.CandidateInstitution.Name = proposed.Name
		}
		if proposed.FullName != "" {
			preview.CandidateInstitution.FullName = proposed.FullName
		}
		if proposed.ScheduleURL != "" {
			preview.CandidateInstitution.ScheduleURL = proposed.ScheduleURL
		}
		if proposed.Timezone != "" {
			preview.CandidateInstitution.Timezone = proposed.Timezone
		}
		if proposed.Locale != "" {
			preview.CandidateInstitution.Locale = proposed.Locale
		}
	}
	return preview, nil
}

func (s *Store) ParserSnapshotSchedule(
	ctx context.Context,
	snapshotID, groupID string,
) (*backoffice.SnapshotScheduleComparison, error) {
	repo := postgres.NewParserSnapshotRepository(s.db)
	candidate, err := repo.Get(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	if candidate == nil {
		return nil, backoffice.ErrNotFound
	}
	current, _, err := s.currentParserSnapshot(ctx, repo, candidate.DataSourceID)
	if err != nil {
		return nil, err
	}
	comparison := backoffice.BuildSnapshotSchedule(candidate, current, groupID)
	if comparison == nil {
		return nil, backoffice.ErrNotFound
	}
	return comparison, nil
}

func (s *Store) currentParserSnapshot(
	ctx context.Context,
	repo *postgres.ParserSnapshotRepository,
	sourceID string,
) (*domain.ParserSnapshot, string, error) {
	var currentID string
	err := s.db.GetContext(ctx, &currentID, `
		SELECT COALESCE((SELECT active.current_snapshot_id FROM data_sources active
 WHERE active.university_id=candidate.university_id AND active.lifecycle_status='active' ORDER BY active.id LIMIT 1), '')
 FROM data_sources candidate WHERE candidate.id=$1`, sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", backoffice.ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("load current parser snapshot id: %w", err)
	}
	if currentID == "" {
		return nil, "", nil
	}
	current, err := repo.Get(ctx, currentID)
	if err != nil {
		return nil, currentID, err
	}
	return current, currentID, nil
}

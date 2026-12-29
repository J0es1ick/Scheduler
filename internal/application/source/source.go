package source

import (
	"context"
	"errors"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type ResponseDiagnostic struct {
	Category        string
	Summary         string
	HTTPStatus      int
	ContentType     string
	ResponseSize    int
	ResponseSHA256  string
	ResponsePreview string
	Retryable       bool
	StopBatch       bool
}

type DiagnosticError struct {
	Err        error
	Diagnostic ResponseDiagnostic
}

func (e *DiagnosticError) Error() string {
	if e == nil || e.Err == nil {
		return "source response diagnostic error"
	}
	return e.Err.Error()
}

func (e *DiagnosticError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func NewDiagnosticError(
	err error,
	diagnostic ResponseDiagnostic,
) error {
	return &DiagnosticError{Err: err, Diagnostic: diagnostic}
}

func ExtractResponseDiagnostic(
	err error,
) (ResponseDiagnostic, bool) {
	var diagnosticError *DiagnosticError
	if !errors.As(err, &diagnosticError) || diagnosticError == nil {
		return ResponseDiagnostic{}, false
	}
	return diagnosticError.Diagnostic, true
}

type Adapter interface {
	Name() string
	UniversityID() string
	SetSemesterID(id string)
	FetchGroups(ctx context.Context) ([]domain.Group, error)
	FetchSchedule(ctx context.Context, groupID string) ([]domain.Lesson, error)
}

type SnapshotProvider interface {
	ScheduleSnapshot(sourceID string) (*domain.ScheduleSnapshot, error)
}

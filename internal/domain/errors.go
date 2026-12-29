package domain

import "errors"

var (
	ErrNotFound              = errors.New("not found")
	ErrPersonalConflict      = errors.New("personal schedule changed")
	ErrConnectorSuperseded   = errors.New("connector snapshot superseded by a newer publication")
	ErrConnectorClaimLost    = errors.New("connector ingestion claim was lost")
	ErrSupportRequestBlocked = errors.New("support requests are blocked for this user")
	ErrSupportRequestLimit   = errors.New("support request limit reached")
)

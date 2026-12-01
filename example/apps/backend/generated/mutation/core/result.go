package mutation

import "errors"

type Outcome string

const (
	OutcomeModified   Outcome = "modified"
	OutcomeUnchanged  Outcome = "unchanged"
	OutcomeNotMatched Outcome = "not_matched"
	OutcomeConflict   Outcome = "conflict"
	OutcomeNotFound   Outcome = "not_found"
	OutcomeUnknown    Outcome = "unknown"
	OutcomeRejected   Outcome = "rejected"
)

type Result struct {
	Outcome       Outcome
	MatchedCount  int64
	ModifiedCount int64
	CountsKnown   bool
}

var (
	ErrUnsupported    = errors.New("atomic mutation unsupported")
	ErrUnauthorized   = errors.New("atomic mutation unauthorized")
	ErrInvalid        = errors.New("invalid atomic mutation")
	ErrUnknownOutcome = errors.New("atomic mutation outcome unknown")
)

// PostCommitError reports a hook failure after an acknowledged database write.
// The accompanying Result remains authoritative.
type PostCommitError struct{ Err error }

func (e *PostCommitError) Error() string { return "post-mutation hook failed: " + e.Err.Error() }
func (e *PostCommitError) Unwrap() error { return e.Err }

// Acknowledged classifies a single-document write without guessing the reason
// for a non-match. Invalid counts indicate a violated backend contract.
func Acknowledged(matched, modified int64) (Result, error) {
	r := Result{Outcome: OutcomeUnknown}
	if matched < 0 || matched > 1 || modified < 0 || modified > matched {
		return r, ErrUnknownOutcome
	}
	r.CountsKnown = true
	r.MatchedCount, r.ModifiedCount = matched, modified
	switch {
	case matched == 0:
		r.Outcome = OutcomeNotMatched
	case modified == 0:
		r.Outcome = OutcomeUnchanged
	default:
		r.Outcome = OutcomeModified
	}
	return r, nil
}

package discovery

// Finding status lifecycle rules for discovery findings.
//
// status flow: suggested → in_review → validated|rejected, with
// validated/rejected reopenable to in_review (or suggested).

type findingStatusError string

func (e findingStatusError) Error() string { return string(e) }

const (
	errFindingStatus       findingStatusError = "status must be suggested|in_review|validated|rejected"
	errFindingStatusLocked findingStatusError = "validated/rejected findings can only move to in_review or suggested"
)

// ValidateFindingStatusTransition reports an error when the to-status is
// unknown or the from→to transition is disallowed.
func ValidateFindingStatusTransition(from, to string) error {
	switch to {
	case "suggested", "in_review", "validated", "rejected":
	default:
		return errFindingStatus
	}
	if from == to {
		return nil
	}
	// Allow any non-terminal → any; validated/rejected can reopen to in_review only.
	switch from {
	case "validated", "rejected":
		if to != "in_review" && to != "suggested" {
			return errFindingStatusLocked
		}
	}
	return nil
}

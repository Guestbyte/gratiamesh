package agentrun

import "errors"

// ErrPermanentRun marks async run failures that must not be retried by the job runner.
var ErrPermanentRun = errors.New("permanent agent run error")

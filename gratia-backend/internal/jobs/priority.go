package jobs

import "gratia/internal/jobqueue"

func DefaultPriority(kind string) int16 {
	return jobqueue.DefaultPriority(kind)
}

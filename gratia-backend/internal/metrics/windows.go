package metrics

import "gratia/internal/db"

// windowFromGlobal projects the all-time "raw" stats row into a Window.
// Latency / error counters aren't tracked at the global level, so they
// default to zero.
func windowFromGlobal(g db.UsageStatsChatGlobalRow) Window {
	return Window{
		Requests:    g.TotalRequests,
		TokensIn:    g.TokensIn,
		TokensOut:   g.TokensOut,
		TokensTotal: g.TokensTotal,
		UniqueUsers: g.UniqueUsers,
	}
}

// windowFromAllGlobal is the combined-source counterpart of windowFromGlobal.
func windowFromAllGlobal(g db.UsageStatsChatAllGlobalRow) Window {
	return Window{
		Requests:    g.TotalRequests,
		TokensIn:    g.TokensIn,
		TokensOut:   g.TokensOut,
		TokensTotal: g.TokensTotal,
		UniqueUsers: g.UniqueUsers,
	}
}

// windowFromStats projects the per-source / per-window stats row.
func windowFromStats(w db.UsageStatsChatWindowRow) Window {
	return windowFromCounts(w.TotalRequests, w.TokensIn, w.TokensOut, w.TokensTotal, w.UniqueUsers, w.AvgLatencyMs, w.ErrorCount)
}

// windowFromStatsAll is the combined-source counterpart of windowFromStats.
func windowFromStatsAll(w db.UsageStatsChatWindowAllRow) Window {
	return windowFromCounts(w.TotalRequests, w.TokensIn, w.TokensOut, w.TokensTotal, w.UniqueUsers, w.AvgLatencyMs, w.ErrorCount)
}

// windowFromCounts is the shared constructor that also computes ErrorRate
// (kept pure: zero requests → zero rate, not NaN).
func windowFromCounts(req, tin, tout, tt, users int64, avgLat float64, errCount int64) Window {
	w := Window{
		Requests:     req,
		TokensIn:     tin,
		TokensOut:    tout,
		TokensTotal:  tt,
		UniqueUsers:  users,
		AvgLatencyMs: avgLat,
		ErrorCount:   errCount,
	}
	if req > 0 {
		w.ErrorRate = float64(errCount) / float64(req)
	}
	return w
}

package server

// registerEvalRoutes wires Evaluation dataset APIs (Épica 0).
func (s *Server) registerEvalRoutes(deps routeDeps) {
	s.registerEvalDatasetRoutes(deps)
	s.registerEvalSuiteRoutes(deps)
	s.registerEvalRunRoutes(deps)
}

package server

func (s *Server) routes() {
	s.ragRoutes()
	s.taskRoutes()
	s.reviewRoutes()
	s.delegationRoutes()
	s.adminRoutes()
	s.archiveRoutes()
	s.mobileReplicaRoutes()
	s.externalRoutes()
	s.pluginRoutes()
	s.llmRoutes()
	s.systemRoutes()
	s.pluginAuthRoutes()
	s.connectorRoutes()
	s.diagnosticRoutes()
	s.diagnosticDeliveryRoutes()
	s.diagnosticRecommendationRoutes()
	s.temporaryCorrectionRoutes()
}

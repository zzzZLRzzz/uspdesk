package restapi

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/devices", s.handleDevices)
	s.mux.HandleFunc("POST /api/devices/{id}/requests", s.handleDeviceRequest)
	s.mux.HandleFunc("GET /api/history", s.handleHistory)
	s.mux.HandleFunc("GET /api/trace", s.handleTrace)
	s.mux.HandleFunc("GET /api/logs", s.handleLogs)
	s.mux.HandleFunc("GET /api/identity", s.handleGetIdentity)
	s.mux.HandleFunc("PUT /api/identity", s.handlePutIdentity)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/config/transports/ws", s.handlePutWSTransport)
	s.mux.HandleFunc("PUT /api/config/transports/wss", s.handlePutWSSTransport)
	s.mux.HandleFunc("PUT /api/config/transports/mqtt", s.handlePutMQTTTransport)
	s.mux.HandleFunc("PUT /api/config/transports/mqtts", s.handlePutMQTTSTransport)
	s.mux.HandleFunc("GET /api/request-templates", s.handleListTemplates)
	s.mux.HandleFunc("POST /api/request-templates", s.handleCreateTemplate)
	s.mux.HandleFunc("PUT /api/request-templates/{id}", s.handleUpdateTemplate)
	s.mux.HandleFunc("DELETE /api/request-templates/{id}", s.handleDeleteTemplate)
}

package restapi

import "encoding/json"

type deviceRequest struct {
	MTPType   string          `json:"mtp_type"`
	Op        string          `json:"op"`
	Args      json.RawMessage `json:"args"`
	TimeoutMS int             `json:"timeout_ms"`
}

type identityRequest struct {
	EndpointID string `json:"endpoint_id"`
}

type identityResponse struct {
	EndpointID string `json:"endpoint_id"`
}

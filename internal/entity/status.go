package entity

// TransportEndpoint is one agent-facing URL derived from a bound transport.
// Scope is "loopback" (same host only), "lan" (wildcard bind, LAN address) or
// "address" (transport bound to one explicit non-loopback address).
type TransportEndpoint struct {
	Scope string `json:"scope"`
	URL   string `json:"url"`
}

// TransportStatus describes a configured transport for /api/status.
type TransportStatus struct {
	Type      ConnType            `json:"type"`
	Secure    bool                `json:"secure"`
	Enabled   bool                `json:"enabled"`
	Listening bool                `json:"listening"`
	Listen    string              `json:"listen,omitempty"`
	Path      string              `json:"path,omitempty"`
	Topic     string              `json:"topic,omitempty"`
	Endpoints []TransportEndpoint `json:"endpoints,omitempty"`
}

// SystemStatus is the payload returned by /api/status.
type SystemStatus struct {
	Version          string            `json:"version"`
	ControllerID     string            `json:"controller_id"`
	UIAddr           string            `json:"ui_addr"`
	MockAgentEnabled bool              `json:"mock_agent_enabled"`
	Plaintext        bool              `json:"plaintext"`
	DataDir          string            `json:"data_dir"`
	ConfigPath       string            `json:"config_path"`
	Transports       []TransportStatus `json:"transports"`
}

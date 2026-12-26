package entity

import "time"

// RequestTemplate is a saved Device Debug request (operation and JSON args)
// that can be reused from the web UI.
type RequestTemplate struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Op        string    `json:"op"`
	Args      string    `json:"args"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

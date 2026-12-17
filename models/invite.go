package models

import "time"

// Invite contains only owner-visible metadata. The code is returned separately at creation.
type Invite struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created_at"`
	Expires time.Time `json:"expires_at"`
	Expired bool      `json:"expired"`
}

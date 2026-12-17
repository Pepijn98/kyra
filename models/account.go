package models

import "net/mail"

// ValidEmail accepts a bare address, not a display name or an address list.
func ValidEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

package utils

import "log"

// NewLogger returns the standard structured-by-call-site logger used by the service.
func NewLogger() *log.Logger {
	return log.Default()
}

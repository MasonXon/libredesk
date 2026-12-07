package models

// OutboundRedaction applies the redaction configuration loaded once for a
// customer reply, so its body and quoted history share one lookup.
type OutboundRedaction interface {
	RedactReply(content string) string
	RedactHistory(content string) string
	Close()
}

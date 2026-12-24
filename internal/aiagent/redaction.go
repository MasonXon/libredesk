package aiagent

import "github.com/abhinavxd/libredesk/internal/redact"

func redactAssistantReply(text string) string {
	out, _ := redact.ApplyRules(redact.DefaultRules(), text)
	return out
}

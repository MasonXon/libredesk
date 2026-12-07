package template

import (
	"strings"

	"github.com/knadh/go-i18n"
)

// TranslationFunc exposes the configured language's i18n map to stored
// templates as {{ T "key" }}. Built-in templates use it so notification
// content follows app.lang; custom templates keep their literal text.
func TranslationFunc(i18n *i18n.I18n) func(string, ...string) string {
	return func(key string, params ...string) string {
		return i18n.Ts(key, params...)
	}
}

// localizeBuiltinTemplate replaces English copy in a built-in template with
// translation actions, leaving Go template actions, URLs and markup intact.
// Custom template bodies are never rewritten.
func localizeBuiltinTemplate(name, body string) string {
	switch name {
	case TmplConversationAssigned:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"A new conversation has been assigned to you:",
			`{{ T "notification.template.assigned" }}:`,
			"Reference number:",
			`{{ T "notification.template.reference" }}:`,
			"Subject:",
			`{{ T "notification.template.subject" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplNewReply:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"{{ .Author.FullName }} replied to a conversation assigned to you:",
			`{{ T "notification.template.newReplyAssigned" "author" .Author.FullName }}:`,
			"Reference number:",
			`{{ T "notification.template.reference" }}:`,
			"Subject:",
			`{{ T "notification.template.subject" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplNewReplyParticipating:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"{{ .Author.FullName }} replied to a conversation you are participating in:",
			`{{ T "notification.template.newReplyParticipating" "author" .Author.FullName }}:`,
			"Reference number:",
			`{{ T "notification.template.reference" }}:`,
			"Subject:",
			`{{ T "notification.template.subject" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplConversationReopened:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"{{ .Author.FullName }} replied and reopened a conversation assigned to you:",
			`{{ T "notification.template.reopened" "author" .Author.FullName }}:`,
			"Reference number:",
			`{{ T "notification.template.reference" }}:`,
			"Subject:",
			`{{ T "notification.template.subject" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplMentioned:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"{{ .MentionedBy.FullName }} mentioned you in a private note on conversation #{{ .Conversation.ReferenceNumber }}.",
			`{{ T "notification.template.mentioned" "author" .MentionedBy.FullName "reference" .Conversation.ReferenceNumber }}.`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplSLABreachWarning:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"This is a notification that the SLA for conversation {{ .Conversation.ReferenceNumber }} is approaching the SLA deadline for {{ .SLA.Metric }}.",
			`{{ T "notification.template.slaWarning" "reference" .Conversation.ReferenceNumber "metric" .SLA.Metric }}`,
			"Details:",
			`{{ T "notification.template.details" }}`,
			"- Conversation reference number:",
			`- {{ T "notification.template.conversationReference" }}:`,
			"- Metric:",
			`- {{ T "notification.template.metric" }}:`,
			"- Due in:",
			`- {{ T "notification.template.dueIn" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplSLABreached:
		return replaceAllOrdered(body,
			"Hi {{ .Recipient.FirstName }},",
			`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
			"This is an urgent alert that the SLA for conversation {{ .Conversation.ReferenceNumber }} has been breached for {{ .SLA.Metric }}. Please take immediate action.",
			`{{ T "notification.template.slaBreached" "reference" .Conversation.ReferenceNumber "metric" .SLA.Metric }}`,
			"Details:",
			`{{ T "notification.template.details" }}`,
			"- Conversation reference number:",
			`- {{ T "notification.template.conversationReference" }}:`,
			"- Metric:",
			`- {{ T "notification.template.metric" }}:`,
			"- Overdue by:",
			`- {{ T "notification.template.overdueBy" }}:`,
			"View Conversation",
			`{{ T "notification.template.viewConversation" }}`,
			"Best regards,",
			`{{ T "notification.template.bestRegards" }}`,
		)
	case TmplCSATRequest:
		return replaceAllOrdered(body,
			"Your conversation ",
			`{{ T "notification.template.csatYourConversation" }} `,
			" has been resolved.",
			` {{ T "notification.template.csatResolved" }}`,
			"We would love to hear how it went.",
			`{{ T "notification.template.csatHint" }}`,
			"How would you rate your experience?",
			`{{ T "notification.template.csatQuestion" }}`,
			"Poor",
			`{{ T "globals.terms.poor" }}`,
			"Fair",
			`{{ T "globals.terms.fair" }}`,
			"Good",
			`{{ T "globals.terms.good" }}`,
			"Great",
			`{{ T "globals.terms.great" }}`,
			"Excellent",
			`{{ T "globals.terms.excellent" }}`,
		)
	}
	return body
}

// localizeBuiltinSubject translates the subject of built-in notification
// templates so the email headline follows app.lang as well as the body.
func localizeBuiltinSubject(name, subject string) string {
	if subject == "" {
		return ""
	}
	switch name {
	case TmplConversationAssigned:
		return replaceAllOrdered(subject,
			"New conversation assigned to you",
			`{{ T "notification.subject.assigned" }}`,
		)
	case TmplNewReply, TmplNewReplyParticipating:
		return replaceAllOrdered(subject,
			"New reply on conversation #{{ .Conversation.ReferenceNumber }}",
			`{{ T "notification.subject.newReply" "reference" .Conversation.ReferenceNumber }}`,
		)
	case TmplConversationReopened:
		return replaceAllOrdered(subject,
			"Conversation #{{ .Conversation.ReferenceNumber }} reopened",
			`{{ T "notification.subject.reopened" "reference" .Conversation.ReferenceNumber }}`,
		)
	case TmplSLABreachWarning:
		return replaceAllOrdered(subject,
			"SLA Alert: Conversation {{ .Conversation.ReferenceNumber }} is approaching SLA deadline for {{ .SLA.Metric }}",
			`{{ T "notification.subject.slaWarning" "reference" .Conversation.ReferenceNumber "metric" .SLA.Metric }}`,
		)
	case TmplSLABreached:
		return replaceAllOrdered(subject,
			"Urgent: SLA Breach for Conversation {{ .Conversation.ReferenceNumber }} for {{ .SLA.Metric }}",
			`{{ T "notification.subject.slaBreached" "reference" .Conversation.ReferenceNumber "metric" .SLA.Metric }}`,
		)
	case TmplMentioned:
		return replaceAllOrdered(subject,
			"{{ .MentionedBy.FullName }} mentioned you in conversation #{{ .Conversation.ReferenceNumber }}",
			`{{ T "notification.subject.mentioned" "author" .MentionedBy.FullName "reference" .Conversation.ReferenceNumber }}`,
		)
	}
	return subject
}

func replaceAllOrdered(s string, pairs ...string) string {
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	return s
}

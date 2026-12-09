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

// commonTemplatePairs are the labels and links shared by the built-in
// notification bodies. They are matched including their surrounding markup so
// template actions such as .Conversation.ReferenceNumber stay untouched.
var commonTemplatePairs = []string{
	"Hi {{ .Recipient.FirstName }},",
	`{{ T "notification.greeting" }} {{ .Recipient.FirstName }},`,
	">Reference</p>",
	`>{{ T "notification.template.reference" }}</p>`,
	">Subject</p>",
	`>{{ T "notification.template.subject" }}</p>`,
	">Customer</p>",
	`>{{ T "notification.template.customer" }}</p>`,
	">Inbox</p>",
	`>{{ T "notification.template.inbox" }}</p>`,
	">Metric</p>",
	`>{{ T "notification.template.metric" }}</p>`,
	">Due in</p>",
	`>{{ T "notification.template.dueIn" }}</p>`,
	">Overdue by</p>",
	`>{{ T "notification.template.overdueBy" }}</p>`,
	">View conversation</a>",
	`>{{ T "notification.template.viewConversation" }}</a>`,
	"Best regards,<br>",
	`{{ T "notification.template.bestRegards" }}<br>`,
}

// localizeBuiltinTemplate replaces English copy in a built-in template with
// translation actions, leaving Go template actions, URLs and markup intact.
// Custom template bodies are never rewritten.
func localizeBuiltinTemplate(name, body string) string {
	var specific []string
	switch name {
	case TmplConversationAssigned:
		specific = []string{
			">A new conversation has been assigned to you</p>",
			`>{{ T "notification.template.assigned" }}</p>`,
			"Review the details and reply from the ticket system.",
			`{{ T "notification.template.assignedHint" }}`,
		}
	case TmplNewReply:
		specific = []string{
			">{{ .Author.FullName }} replied to a conversation assigned to you</p>",
			`>{{ T "notification.template.newReplyAssigned" "author" .Author.FullName }}</p>`,
			"A new customer reply is waiting for your response.",
			`{{ T "notification.template.newReplyHint" }}`,
		}
	case TmplNewReplyParticipating:
		specific = []string{
			">{{ .Author.FullName }} replied to a conversation you are participating in</p>",
			`>{{ T "notification.template.newReplyParticipating" "author" .Author.FullName }}</p>`,
			"A new customer reply is waiting for the team.",
			`{{ T "notification.template.newReplyTeamHint" }}`,
		}
	case TmplConversationReopened:
		specific = []string{
			">{{ .Author.FullName }} replied and reopened a conversation assigned to you</p>",
			`>{{ T "notification.template.reopened" "author" .Author.FullName }}</p>`,
			"The conversation is open again and needs a response.",
			`{{ T "notification.template.reopenedHint" }}`,
		}
	case TmplMentioned:
		specific = []string{
			">{{ .MentionedBy.FullName }} mentioned you in a private note</p>",
			`>{{ T "notification.template.mentioned" "author" .MentionedBy.FullName }}</p>`,
			"You were mentioned on this conversation.",
			`{{ T "notification.template.mentionedHint" }}`,
		}
	case TmplSLABreachWarning:
		specific = []string{
			">SLA deadline approaching</p>",
			`>{{ T "notification.template.slaWarningTitle" }}</p>`,
			"This conversation is approaching its SLA deadline.",
			`{{ T "notification.template.slaWarningHint" }}`,
			"Review the conversation and respond before the deadline.",
			`{{ T "notification.template.reviewBeforeDeadline" }}`,
		}
	case TmplSLABreached:
		specific = []string{
			">SLA breached</p>",
			`>{{ T "notification.template.slaBreachedTitle" }}</p>`,
			"This conversation is past its SLA target and needs immediate attention.",
			`{{ T "notification.template.slaBreachedHint" }}`,
		}
	case TmplCSATRequest:
		return replaceAllOrdered(body,
			">How was your experience?</p>",
			`>{{ T "notification.template.csatQuestion" }}</p>`,
			">Conversation #{{ .Conversation.ReferenceNumber }} has been resolved.</p>",
			`>{{ T "notification.template.csatYourConversation" }} #{{ .Conversation.ReferenceNumber }} {{ T "notification.template.csatResolved" }}</p>`,
			"We would love to hear how it went.",
			`{{ T "notification.template.csatHint" }}`,
			">Poor</span>",
			`>{{ T "globals.terms.poor" }}</span>`,
			">Fair</span>",
			`>{{ T "globals.terms.fair" }}</span>`,
			">Good</span>",
			`>{{ T "globals.terms.good" }}</span>`,
			">Great</span>",
			`>{{ T "globals.terms.great" }}</span>`,
			">Excellent</span>",
			`>{{ T "globals.terms.excellent" }}</span>`,
		)
	}
	if len(specific) == 0 {
		return body
	}
	return replaceAllOrdered(body, append(specific, commonTemplatePairs...)...)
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

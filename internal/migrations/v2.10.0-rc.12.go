package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC12 restyles the built-in notification email bodies so every
// notification shares the same hierarchy, metadata panel and button style.
// Only built-in rows that still have the old default body are touched; admin
// customizations and rows already migrated are left alone.
func V2_10_0_RC12(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for name, migration := range rc12Bodies {
		if _, err := tx.Exec(`
			UPDATE templates
			SET body = $1, updated_at = NOW()
			WHERE type = 'email_notification' AND name = $2 AND is_builtin = TRUE AND body = $3
		`, migration.newBody, name, migration.oldBody); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type bodyMigration struct {
	oldBody string
	newBody string
}

var rc12Bodies = map[string]bodyMigration{
	"Conversation assigned": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>A new conversation has been assigned to you:</p>

<div>
    Reference number: {{ .Conversation.ReferenceNumber }} <br>
    Subject: {{ .Conversation.Subject }}
</div>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>

<div>
    Best regards,<br>
    Libredesk
</div>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">A new conversation has been assigned to you</p>

<p style="margin: 0 0 22px; color: #52525b;">Review the details and reply from the ticket system.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fafafa; border: 1px solid #e4e4e7; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      {{ if .Contact.FullName }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Customer</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Contact.FullName }}{{ if .Contact.Email }} &lt;{{ .Contact.Email }}&gt;{{ end }}</p>
      {{ end }}

      {{ if .Inbox.Name }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Inbox</p>
      <p style="margin: 0; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Inbox.Name }}</p>
      {{ end }}
    </td>
  </tr>
</table>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"New reply from contact": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>{{ .Author.FullName }} replied to a conversation assigned to you:</p>

<div>
    Reference number: {{ .Conversation.ReferenceNumber }} <br>
    Subject: {{ .Conversation.Subject }}
</div>

<blockquote style="background-color: #f5f5f5; padding: 12px; margin: 16px 0; border-left: 4px solid #ddd;">
{{ .Message.Content }}
</blockquote>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>

<div>
    Best regards,<br>
    Libredesk
</div>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">{{ .Author.FullName }} replied to a conversation assigned to you</p>

<p style="margin: 0 0 22px; color: #52525b;">A new customer reply is waiting for your response.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fafafa; border: 1px solid #e4e4e7; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      {{ if .Contact.FullName }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Customer</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Contact.FullName }}{{ if .Contact.Email }} &lt;{{ .Contact.Email }}&gt;{{ end }}</p>
      {{ end }}

      {{ if .Inbox.Name }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Inbox</p>
      <p style="margin: 0; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Inbox.Name }}</p>
      {{ end }}
    </td>
  </tr>
</table>

<blockquote style="margin: 0 0 24px; padding: 14px 16px; background-color: #fafafa; border-left: 3px solid #d4d4d8; border-radius: 0 6px 6px 0; color: #3f3f46; font-size: 14px; line-height: 22px;">
{{ .Message.Content }}
</blockquote>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"New reply on participating conversation": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>{{ .Author.FullName }} replied to a conversation you are participating in:</p>

<div>
    Reference number: {{ .Conversation.ReferenceNumber }} <br>
    Subject: {{ .Conversation.Subject }}
</div>

<blockquote style="background-color: #f5f5f5; padding: 12px; margin: 16px 0; border-left: 4px solid #ddd;">
{{ .Message.Content }}
</blockquote>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>

<div>
    Best regards,<br>
    Libredesk
</div>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">{{ .Author.FullName }} replied to a conversation you are participating in</p>

<p style="margin: 0 0 22px; color: #52525b;">A new customer reply is waiting for the team.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fafafa; border: 1px solid #e4e4e7; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      {{ if .Contact.FullName }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Customer</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Contact.FullName }}{{ if .Contact.Email }} &lt;{{ .Contact.Email }}&gt;{{ end }}</p>
      {{ end }}

      {{ if .Inbox.Name }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Inbox</p>
      <p style="margin: 0; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Inbox.Name }}</p>
      {{ end }}
    </td>
  </tr>
</table>

<blockquote style="margin: 0 0 24px; padding: 14px 16px; background-color: #fafafa; border-left: 3px solid #d4d4d8; border-radius: 0 6px 6px 0; color: #3f3f46; font-size: 14px; line-height: 22px;">
{{ .Message.Content }}
</blockquote>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"Conversation reopened": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>{{ .Author.FullName }} replied and reopened a conversation assigned to you:</p>

<div>
    Reference number: {{ .Conversation.ReferenceNumber }} <br>
    Subject: {{ .Conversation.Subject }}
</div>

<blockquote style="background-color: #f5f5f5; padding: 12px; margin: 16px 0; border-left: 4px solid #ddd;">
{{ .Message.Content }}
</blockquote>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>

<div>
    Best regards,<br>
    Libredesk
</div>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">{{ .Author.FullName }} replied and reopened a conversation assigned to you</p>

<p style="margin: 0 0 22px; color: #52525b;">The conversation is open again and needs a response.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fafafa; border: 1px solid #e4e4e7; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      {{ if .Contact.FullName }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Customer</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Contact.FullName }}{{ if .Contact.Email }} &lt;{{ .Contact.Email }}&gt;{{ end }}</p>
      {{ end }}

      {{ if .Inbox.Name }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Inbox</p>
      <p style="margin: 0; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Inbox.Name }}</p>
      {{ end }}
    </td>
  </tr>
</table>

<blockquote style="margin: 0 0 24px; padding: 14px 16px; background-color: #fafafa; border-left: 3px solid #d4d4d8; border-radius: 0 6px 6px 0; color: #3f3f46; font-size: 14px; line-height: 22px;">
{{ .Message.Content }}
</blockquote>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"SLA breach warning": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>This is a notification that the SLA for conversation {{ .Conversation.ReferenceNumber }} is approaching the SLA deadline for {{ .SLA.Metric }}.</p>

<p>
  Details:<br>
  - Conversation reference number: {{ .Conversation.ReferenceNumber }}<br>
  - Metric: {{ .SLA.Metric }}<br>
  - Due in: {{ .SLA.DueIn }}
</p>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>


<p>
  Best regards,<br>
  Libredesk
</p>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">SLA deadline approaching</p>

<p style="margin: 0 0 22px; color: #52525b;">This conversation is approaching its SLA deadline.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fffbeb; border: 1px solid #fde68a; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #92400e;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #92400e;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #92400e;">Metric</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .SLA.Metric }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #92400e;">Due in</p>
      <p style="margin: 0; font-size: 16px; line-height: 24px; font-weight: 600; color: #92400e;">{{ .SLA.DueIn }}</p>
    </td>
  </tr>
</table>

<p style="margin: 0 0 24px; color: #52525b; font-size: 13px; line-height: 20px;">Review the conversation and respond before the deadline.</p>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"SLA breached": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>This is an urgent alert that the SLA for conversation {{ .Conversation.ReferenceNumber }} has been breached for {{ .SLA.Metric }}. Please take immediate action.</p>

<p>
  Details:<br>
  - Conversation reference number: {{ .Conversation.ReferenceNumber }}<br>
  - Metric: {{ .SLA.Metric }}<br>
  - Overdue by: {{ .SLA.OverdueBy }}
</p>

<p>
    <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}">View Conversation</a>
</p>


<p>
  Best regards,<br>
  Libredesk
</p>

`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">SLA breached</p>

<p style="margin: 0 0 22px; color: #52525b;">This conversation is past its SLA target and needs immediate attention.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fef2f2; border: 1px solid #fecaca; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #991b1b;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #991b1b;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #991b1b;">Metric</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .SLA.Metric }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #991b1b;">Overdue by</p>
      <p style="margin: 0; font-size: 16px; line-height: 24px; font-weight: 600; color: #991b1b;">{{ .SLA.OverdueBy }}</p>
    </td>
  </tr>
</table>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/assigned/conversation/{{ .Conversation.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"Mentioned in conversation": {
		oldBody: `
<p>Hi {{ .Recipient.FirstName }},</p>

<p>{{ .MentionedBy.FullName }} mentioned you in a private note on conversation #{{ .Conversation.ReferenceNumber }}.</p>

<blockquote style="background-color: #f5f5f5; padding: 12px; margin: 16px 0; border-left: 4px solid #ddd;">
{{ .Message.Content }}
</blockquote>

<p>
<a href="{{ RootURL }}/inboxes/mentioned/conversation/{{ .Conversation.UUID }}?scrollTo={{ .Message.UUID }}">View Conversation</a>
</p>

<p>
Best regards,<br>
libredesk
</p>
`,
		newBody: `<p>Hi {{ .Recipient.FirstName }},</p>

<p style="margin: 0 0 8px; font-size: 19px; line-height: 26px; font-weight: 600; color: #09090b;">{{ .MentionedBy.FullName }} mentioned you in a private note</p>

<p style="margin: 0 0 22px; color: #52525b;">You were mentioned on this conversation.</p>

<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; margin: 0 0 24px; background-color: #fafafa; border: 1px solid #e4e4e7; border-collapse: separate; border-radius: 8px;">
  <tr>
    <td style="padding: 18px 20px;">
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Reference</p>
      <p style="margin: 0 0 14px; font-size: 16px; line-height: 24px; font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</p>

      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Subject</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Conversation.Subject }}</p>

      {{ if .Contact.FullName }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Customer</p>
      <p style="margin: 0 0 14px; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Contact.FullName }}{{ if .Contact.Email }} &lt;{{ .Contact.Email }}&gt;{{ end }}</p>
      {{ end }}

      {{ if .Inbox.Name }}
      <p style="margin: 0 0 2px; font-size: 12px; line-height: 16px; color: #71717a;">Inbox</p>
      <p style="margin: 0; font-size: 15px; line-height: 22px; color: #09090b;">{{ .Inbox.Name }}</p>
      {{ end }}
    </td>
  </tr>
</table>

<blockquote style="margin: 0 0 24px; padding: 14px 16px; background-color: #fafafa; border-left: 3px solid #d4d4d8; border-radius: 0 6px 6px 0; color: #3f3f46; font-size: 14px; line-height: 22px;">
{{ .Message.Content }}
</blockquote>

<p style="margin: 0 0 24px;">
  <a href="{{ RootURL }}/inboxes/mentioned/conversation/{{ .Conversation.UUID }}?scrollTo={{ .Message.UUID }}" style="display: inline-block; background-color: #18181b; border-radius: 6px; padding: 11px 22px; color: #fafafa; font-size: 14px; font-weight: 500; line-height: 20px; text-decoration: none;">View conversation</a>
</p>

<p style="margin: 0;">Best regards,<br>{{ BrandName }}</p>`,
	},
	"CSAT request": {
		oldBody: `
<p style="margin: 0 0 4px; font-size: 15px; color: #374151; text-align: center; line-height: 1.5;">
  Your conversation <strong style="color: #111827;">#{{ .Conversation.ReferenceNumber }}</strong> has been resolved.
</p>
<p style="margin: 0 0 28px; font-size: 13px; color: #9ca3af; text-align: center;">
  We would love to hear how it went.
</p>
<p style="margin: 0 0 20px; font-size: 14px; font-weight: 600; color: #374151; text-align: center;">
  How would you rate your experience?
</p>
<!-- Variable CSATUUID is also available -->
<div style="text-align: center; margin: 0 auto; max-width: 400px; font-size: 0;">
  <div style="display: inline-block; width: 72px; text-align: center; vertical-align: top; padding: 4px 0;">
    <a href="{{ .CSATLink }}?rating=1" style="text-decoration: none; display: block;">
      <span style="font-size: 34px; display: block; line-height: 1.4;">&#128546;</span>
      <span style="font-size: 10px; display: block; font-weight: 600; color: #b0b5bd; text-transform: uppercase; letter-spacing: 0.05em; margin-top: 4px;">Poor</span>
    </a>
  </div>
  <div style="display: inline-block; width: 72px; text-align: center; vertical-align: top; padding: 4px 0;">
    <a href="{{ .CSATLink }}?rating=2" style="text-decoration: none; display: block;">
      <span style="font-size: 34px; display: block; line-height: 1.4;">&#128533;</span>
      <span style="font-size: 10px; display: block; font-weight: 600; color: #b0b5bd; text-transform: uppercase; letter-spacing: 0.05em; margin-top: 4px;">Fair</span>
    </a>
  </div>
  <div style="display: inline-block; width: 72px; text-align: center; vertical-align: top; padding: 4px 0;">
    <a href="{{ .CSATLink }}?rating=3" style="text-decoration: none; display: block;">
      <span style="font-size: 34px; display: block; line-height: 1.4;">&#128522;</span>
      <span style="font-size: 10px; display: block; font-weight: 600; color: #b0b5bd; text-transform: uppercase; letter-spacing: 0.05em; margin-top: 4px;">Good</span>
    </a>
  </div>
  <div style="display: inline-block; width: 72px; text-align: center; vertical-align: top; padding: 4px 0;">
    <a href="{{ .CSATLink }}?rating=4" style="text-decoration: none; display: block;">
      <span style="font-size: 34px; display: block; line-height: 1.4;">&#128515;</span>
      <span style="font-size: 10px; display: block; font-weight: 600; color: #b0b5bd; text-transform: uppercase; letter-spacing: 0.05em; margin-top: 4px;">Great</span>
    </a>
  </div>
  <div style="display: inline-block; width: 72px; text-align: center; vertical-align: top; padding: 4px 0;">
    <a href="{{ .CSATLink }}?rating=5" style="text-decoration: none; display: block;">
      <span style="font-size: 34px; display: block; line-height: 1.4;">&#129321;</span>
      <span style="font-size: 10px; display: block; font-weight: 600; color: #b0b5bd; text-transform: uppercase; letter-spacing: 0.05em; margin-top: 4px;">Excellent</span>
    </a>
  </div>
</div>
`,
		newBody: `<p style="margin: 0 0 8px; font-size: 21px; line-height: 28px; font-weight: 600; color: #09090b; text-align: center;">How was your experience?</p>

<p style="margin: 0 0 6px; font-size: 14px; line-height: 22px; color: #52525b; text-align: center;">Conversation #{{ .Conversation.ReferenceNumber }} has been resolved.</p>

<p style="margin: 0 0 24px; font-size: 13px; line-height: 20px; color: #71717a; text-align: center;">We would love to hear how it went.</p>

<table role="presentation" cellpadding="0" cellspacing="0" align="center" style="margin: 0 auto;">
  <tr>
    <td style="padding: 0 4px;">
      <a href="{{ .CSATLink }}?rating=1" style="display: block; width: 64px; padding: 12px 6px; background-color: #fafafa; border: 1px solid #e4e4e7; border-radius: 8px; text-decoration: none; text-align: center;">
        <span style="font-size: 30px; line-height: 1.4; display: block;">&#128546;</span>
        <span style="font-size: 10px; line-height: 14px; font-weight: 600; color: #71717a; text-transform: uppercase; letter-spacing: 0.04em; display: block; margin-top: 4px;">Poor</span>
      </a>
    </td>
    <td style="padding: 0 4px;">
      <a href="{{ .CSATLink }}?rating=2" style="display: block; width: 64px; padding: 12px 6px; background-color: #fafafa; border: 1px solid #e4e4e7; border-radius: 8px; text-decoration: none; text-align: center;">
        <span style="font-size: 30px; line-height: 1.4; display: block;">&#128533;</span>
        <span style="font-size: 10px; line-height: 14px; font-weight: 600; color: #71717a; text-transform: uppercase; letter-spacing: 0.04em; display: block; margin-top: 4px;">Fair</span>
      </a>
    </td>
    <td style="padding: 0 4px;">
      <a href="{{ .CSATLink }}?rating=3" style="display: block; width: 64px; padding: 12px 6px; background-color: #fafafa; border: 1px solid #e4e4e7; border-radius: 8px; text-decoration: none; text-align: center;">
        <span style="font-size: 30px; line-height: 1.4; display: block;">&#128522;</span>
        <span style="font-size: 10px; line-height: 14px; font-weight: 600; color: #71717a; text-transform: uppercase; letter-spacing: 0.04em; display: block; margin-top: 4px;">Good</span>
      </a>
    </td>
    <td style="padding: 0 4px;">
      <a href="{{ .CSATLink }}?rating=4" style="display: block; width: 64px; padding: 12px 6px; background-color: #fafafa; border: 1px solid #e4e4e7; border-radius: 8px; text-decoration: none; text-align: center;">
        <span style="font-size: 30px; line-height: 1.4; display: block;">&#128515;</span>
        <span style="font-size: 10px; line-height: 14px; font-weight: 600; color: #71717a; text-transform: uppercase; letter-spacing: 0.04em; display: block; margin-top: 4px;">Great</span>
      </a>
    </td>
    <td style="padding: 0 4px;">
      <a href="{{ .CSATLink }}?rating=5" style="display: block; width: 64px; padding: 12px 6px; background-color: #fafafa; border: 1px solid #e4e4e7; border-radius: 8px; text-decoration: none; text-align: center;">
        <span style="font-size: 30px; line-height: 1.4; display: block;">&#129321;</span>
        <span style="font-size: 10px; line-height: 14px; font-weight: 600; color: #71717a; text-transform: uppercase; letter-spacing: 0.04em; display: block; margin-top: 4px;">Excellent</span>
      </a>
    </td>
  </tr>
</table>`,
	},
}

export const DEFAULT_OUTGOING_TEMPLATE_BODY = `<!doctype html>
<html lang="{{ Lang }}" style="background-color: #f4f4f5;">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>
    img { max-width: 100%; height: auto; }
    a { color: #0066cc; }
    pre { white-space: pre-wrap; overflow-wrap: anywhere; background-color: #f4f4f4; padding: 12px; border-radius: 6px; }
    blockquote { margin-left: 0; margin-right: 0; }
    @media screen and (max-width: 600px) {
      .email-shell { padding: 16px 12px !important; }
      .email-card { padding: 24px 20px !important; }
    }
  </style>
</head>
<body style="margin: 0; background-color: #f4f4f5; font-family: Geist, -apple-system, BlinkMacSystemFont, Segoe UI, Roboto, Helvetica, Arial, sans-serif; font-size: 14px; line-height: 1.6; color: #09090b;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%; background-color: #f4f4f5;">
    <tr>
      <td class="email-shell" align="center" style="padding: 32px 16px;">
        <table role="presentation" width="680" cellpadding="0" cellspacing="0" style="width: 100%; max-width: 680px; table-layout: fixed;">
          <tr>
            <td class="email-card" style="padding: 28px; background-color: #ffffff; border: 1px solid #e4e4e7; border-radius: 8px; text-align: left;">
              <div style="padding-bottom: 16px; margin-bottom: 24px; border-bottom: 1px solid #e4e4e7;">
                <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width: 100%;">
                  <tr>
                    <td align="left" style="vertical-align: middle; line-height: 1;">
                      {{ if ne LogoURL "" }}
                      <img src="{{ LogoURL }}" alt="{{ BrandName }}" height="24" style="display: block; height: 24px; width: auto; max-width: 100%; border: 0;">
                      {{ end }}
                    </td>
                    <td align="right" style="vertical-align: middle; font-size: 12px; line-height: 18px; color: #71717a;">
                      {{ T "notification.template.reference" }} <span style="font-weight: 600; color: #09090b;">#{{ .Conversation.ReferenceNumber }}</span>
                    </td>
                  </tr>
                </table>
              </div>

              <p style="margin: 0 0 20px;">{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

              <div style="overflow-wrap: anywhere; word-wrap: break-word;">
                {{ template "content" . }}
              </div>

              <p style="margin: 24px 0 0;">{{ T "notification.template.bestRegards" }}</p>

            </td>
          </tr>
          {{ if EmailFooter }}
          <tr>
            <td align="center" style="padding-top: 16px; text-align: center; font-size: 12px; line-height: 18px; color: #71717a;">
              {{ EmailFooter }}
            </td>
          </tr>
          {{ end }}
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`

export const BUILT_IN_TEMPLATE_BODIES = {
  'Conversation assigned': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'New reply from contact': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'New reply on participating conversation': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'Conversation reopened': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'SLA breach warning': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'SLA breached': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'Mentioned in conversation': `<p>{{ T "notification.greetingLine" "name" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>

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
  'CSAT request': `<p style="margin: 0 0 8px; font-size: 21px; line-height: 28px; font-weight: 600; color: #09090b; text-align: center;">How was your experience?</p>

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
</table>`
}

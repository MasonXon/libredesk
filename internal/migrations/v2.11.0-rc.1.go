package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC1 seeds a branded default outgoing email template. Without one,
// reply emails fall back to the bare reply body, so customers receive an
// unstyled message with no ticket reference or footer. Installs still running
// the previous stock default layout are upgraded to the new body; an admin's
// own custom default layout is left alone.
func V2_11_0_RC1(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Replace the stock layout that earlier versions prefilled in the template
	// editor. Anything an admin edited no longer matches this body.
	if _, err := tx.Exec(`
		UPDATE templates
		SET body = $1, updated_at = NOW()
		WHERE is_default IS TRUE
		  AND regexp_replace(body, '\s+', '', 'g') = regexp_replace($2, '\s+', '', 'g')
	`, defaultOutgoingEmailTemplateBody, legacyDefaultOutgoingEmailTemplateBody); err != nil {
		return err
	}

	// Greet with the recipient's full name everywhere, matching the default
	// outgoing layout. Only the stock greeting line is rewritten; custom
	// notification bodies are untouched.
	if _, err := tx.Exec(`
		UPDATE templates
		SET body = replace(body, $1, $2), updated_at = NOW()
		WHERE type = 'email_notification' AND is_builtin IS TRUE
		  AND position($1 in body) > 0
	`, legacyNotificationGreeting, notificationGreeting); err != nil {
		return err
	}

	if _, err := tx.Exec(`
		INSERT INTO templates (type, body, is_default, name, subject, is_builtin)
		SELECT 'email_outgoing'::template_type, $1, TRUE, 'Default reply', NULL, TRUE
		WHERE NOT EXISTS (SELECT 1 FROM templates WHERE is_default IS TRUE)
	`, defaultOutgoingEmailTemplateBody); err != nil {
		return err
	}

	return tx.Commit()
}

// legacyDefaultOutgoingEmailTemplateBody is the stock layout the template
// editor prefilled before the branded default existed.
const legacyDefaultOutgoingEmailTemplateBody = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <style>
    img { max-width: 100%; height: auto; }
    a { color: #0055d4; }
    pre { white-space: pre-wrap; overflow-wrap: anywhere; background-color: #f4f4f4; padding: 12px; }
    @media screen and (max-width: 600px) {
      .email-container { padding: 16px 8px !important; }
      .email-card { padding: 24px 20px !important; }
    }
  </style>
</head>
<body style="margin: 0; background-color: #f0f1f3; font-family: 'Helvetica Neue', 'Segoe UI', Helvetica, Arial, sans-serif; font-size: 15px; line-height: 26px; color: #444;">
  <div class="email-container" style="padding: 32px 16px;">
    <div class="email-card" style="max-width: 525px; margin: 0 auto; padding: 32px; background-color: #fff; border-radius: 5px; overflow-wrap: anywhere;">
      {{/* Optional logo. Replace the image URL and alt text, or remove this div. */}}
      <div style="margin-bottom: 28px;">
        <img src="{{ LogoURL }}" alt="{{ BrandName }}" width="150" style="display: block; width: 150px; max-width: 100%; height: auto; border: 0;">
      </div>

      {{/* Uses the recipient's first name when available, otherwise displays Hi. */}}
      <p style="margin: 0 0 20px;">Hi{{ if .Recipient.FirstName }} {{ .Recipient.FirstName }}{{ end }},</p>

      {{/* Required reply content. Keep the following template call exactly once. */}}
      {{ template "content" . }}

      {{/* Displays the signature when the author's first name is available. */}}
      {{ if .Author.FirstName }}
      <p style="margin: 24px 0 0;">
        Best regards,<br>
        {{ .Author.FirstName }}
      </p>
      {{ end }}

    </div>
  </div>
</body>
</html>
`

const defaultOutgoingEmailTemplateBody = `<!doctype html>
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
</html>
`

const (
	legacyNotificationGreeting = "<p>Hi {{ .Recipient.FirstName }},</p>"
	notificationGreeting       = "<p>{{ T \"notification.greetingLine\" \"name\" (PersonName .Recipient.FirstName .Recipient.LastName) }}</p>"
)

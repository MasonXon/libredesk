package main

import (
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
)

func dispatchForce2FAReminders(app *App, tmplMgr *tmpl.Manager, subject string, recipients []umodels.Force2FARecipient, hours int, send func(notifier.Message) error) (queued, failed int) {
	for _, recipient := range recipients {
		if !stringutil.ValidEmail(recipient.Email) {
			app.lo.Warn("skipping force 2FA reminder with invalid email", "user_id", recipient.ID)
			continue
		}

		setupPath := "/account/profile?setup2fa=1"
		if recipient.Type == umodels.UserTypeContact {
			setupPath = "/portal/account/profile?setup2fa=1"
		}
		content, err := tmplMgr.RenderInMemoryTemplate(tmpl.TmplForce2FAReminder, map[string]any{
			"Hours":     hours,
			"SetupPath": setupPath,
		})
		if err != nil {
			app.lo.Error("error rendering force 2FA reminder", "user_id", recipient.ID, "error", err)
			failed++
			continue
		}

		if err := send(notifier.Message{
			RecipientEmails: []string{recipient.Email},
			Subject:         subject,
			Content:         content,
			Provider:        notifier.ProviderEmail,
		}); err != nil {
			app.lo.Error("error queueing force 2FA reminder", "user_id", recipient.ID, "error", err)
			failed++
			continue
		}
		queued++
	}

	app.lo.Info("force 2FA reminders dispatched", "queued", queued, "failed", failed)
	return queued, failed
}

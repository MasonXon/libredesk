package migrations

import (
	"encoding/json"
	"html"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC17 backfills app.login_footer for databases that ran the earlier
// rc.16 build, which stored the footer as three separate keys.
func V2_10_0_RC17(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	var legacy struct {
		Show bool
		Text string
		URL  string
	}

	rows, err := db.Queryx(`SELECT key, value FROM settings WHERE key IN
		('app.login_footer_show', 'app.login_footer_text', 'app.login_footer_url')`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return err
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		switch key {
		case "app.login_footer_show":
			legacy.Show, _ = value.(bool)
		case "app.login_footer_text":
			legacy.Text, _ = value.(string)
		case "app.login_footer_url":
			legacy.URL, _ = value.(string)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	footer := `<span>Powered by <a href="https://libredesk.io/" target="_blank" rel="noopener" style="color: #71717a; text-decoration: none;">libredesk</a></span>`
	if legacy.Text != "" || legacy.URL != "" || !legacy.Show {
		footer = ""
		if legacy.Text != "" {
			footer = html.EscapeString(legacy.Text)
		}
		if legacy.URL != "" {
			label := footer
			if label == "" {
				label = "libredesk"
			}
			footer = `<a href="` + html.EscapeString(legacy.URL) + `" target="_blank" rel="noopener">` + label + `</a>`
		}
	}
	b, err := json.Marshal(footer)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT INTO settings (key, value) VALUES ('app.login_footer', $1::jsonb)
		ON CONFLICT (key) DO NOTHING`, b)
	return err
}

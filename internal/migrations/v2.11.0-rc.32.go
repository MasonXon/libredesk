package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC32 adds the post-handoff action to support assistants so a handoff
// can hand the conversation to a classification assistant after falling back to
// the fallback team.
func V2_11_0_RC32(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	statements := []string{
		`ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS post_handoff_action TEXT NOT NULL DEFAULT 'fallback_team';`,
		`ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS post_handoff_classifier_id INTEGER NULL REFERENCES ai_assistants(id) ON DELETE SET NULL;`,
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'constraint_ai_assistants_on_post_handoff_action') THEN
				ALTER TABLE ai_assistants
					ADD CONSTRAINT constraint_ai_assistants_on_post_handoff_action CHECK (post_handoff_action IN ('fallback_team', 'classify'));
			END IF;
		END $$;`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

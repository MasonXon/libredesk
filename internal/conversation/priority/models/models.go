package models

import (
	"time"

	"github.com/volatiletech/null/v9"
)

type Priority struct {
	ID            int         `db:"id" json:"id"`
	CreatedAt     time.Time   `db:"created_at" json:"created_at"`
	Name          string      `db:"name" json:"name"`
	SLAPolicyID   null.Int    `db:"sla_policy_id" json:"sla_policy_id"`
	SLAPolicyName null.String `db:"sla_policy_name" json:"sla_policy_name"`
}

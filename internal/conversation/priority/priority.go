// Package priority handles the management of conversation priorities.
package priority

import (
	"database/sql"
	"embed"
	"errors"

	"github.com/abhinavxd/libredesk/internal/conversation/priority/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/go-i18n"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

var (
	//go:embed queries.sql
	efs embed.FS
)

// Manager handles changes to priorities.
type Manager struct {
	q    queries
	lo   *logf.Logger
	i18n *i18n.I18n
}

// Opts contains options for initializing the Manager.
type Opts struct {
	DB   *sqlx.DB
	Lo   *logf.Logger
	I18n *i18n.I18n
}

// queries contains prepared SQL queries.
type queries struct {
	GetAll          *sqlx.Stmt `query:"get-all"`
	Get             *sqlx.Stmt `query:"get"`
	GetByName       *sqlx.Stmt `query:"get-by-name"`
	UpdateSLAPolicy *sqlx.Stmt `query:"update-sla-policy"`
}

// New creates and returns a new instance of the Manager.
func New(opts Opts) (*Manager, error) {
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, opts.DB, efs); err != nil {
		return nil, err
	}
	return &Manager{
		q:    q,
		lo:   opts.Lo,
		i18n: opts.I18n,
	}, nil
}

// GetAll retrieves all priorities.
func (m *Manager) GetAll() ([]models.Priority, error) {
	var priorities = make([]models.Priority, 0)
	if err := m.q.GetAll.Select(&priorities); err != nil {
		m.lo.Error("error fetching priorities", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return priorities, nil
}

// Get retrieves a priority by ID.
func (m *Manager) Get(id int) (models.Priority, error) {
	var priority models.Priority
	if err := m.q.Get.Get(&priority, id); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			m.lo.Error("error fetching priority", "error", err)
		}
		return priority, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return priority, nil
}

// GetByName retrieves a priority by its case-insensitive name. The boolean
// reports whether a matching priority exists.
func (m *Manager) GetByName(name string) (models.Priority, bool, error) {
	var priority models.Priority
	if err := m.q.GetByName.Get(&priority, name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return priority, false, nil
		}
		m.lo.Error("error fetching priority by name", "name", name, "error", err)
		return priority, false, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return priority, true, nil
}

// SetSLAPolicy assigns an SLA policy to a priority. A null value clears the mapping.
func (m *Manager) SetSLAPolicy(id int, slaPolicyID null.Int) error {
	res, err := m.q.UpdateSLAPolicy.Exec(id, slaPolicyID)
	if err != nil {
		m.lo.Error("error updating priority SLA policy", "priority_id", id, "sla_policy_id", slaPolicyID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return envelope.NewError(envelope.NotFoundError, m.i18n.T("validation.notFoundPriority"), nil)
	}
	return nil
}

package integration

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

// insertScionDigestItem queues one comment for the digest reply. It returns nil
// when the comment was already queued.
func (m *Manager) insertScionDigestItem(item models.ScionDigestItem) (*models.ScionDigestItem, error) {
	var inserted models.ScionDigestItem
	if err := m.q.InsertScionDigestItem.Get(
		&inserted,
		item.IntegrationID,
		item.MappingID,
		item.ConversationUUID,
		item.Repo,
		item.IssueNumber,
		item.CommentID,
		item.Author,
		item.CommentCreatedAt,
		item.BodyHTML,
		item.BodyText,
		item.Media,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &inserted, nil
}

func (m *Manager) getScionDigestPendingStats(mappingID int64) (models.ScionDigestPendingStats, error) {
	var stats models.ScionDigestPendingStats
	err := m.q.GetScionDigestPendingStats.Get(&stats, mappingID)
	return stats, err
}

// createScionDigestBatch inserts the batch and attaches pending items in one
// transaction, so items can never be marked batched without a batch.
func (m *Manager) createScionDigestBatch(cfg Config, mapping models.ScionIssue, stats models.ScionDigestPendingStats, reason string) (*models.ScionDigestBatch, error) {
	key := fmt.Sprintf("scion:%d:%d:%d", mapping.ID, stats.MinCommentID.Int64, stats.MaxCommentID.Int64)
	tx, err := m.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var batch models.ScionDigestBatch
	if err := tx.Stmtx(m.q.InsertScionDigestBatch).Get(
		&batch,
		cfg.ID,
		mapping.ID,
		mapping.ConversationUUID,
		mapping.RuleID,
		mapping.Repo,
		mapping.IssueNumber,
		reason,
		key,
		stats.FirstAt.Time,
		stats.LastAt.Time,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	var items []models.ScionDigestItem
	if err := tx.Stmtx(m.q.AttachScionDigestItems).Select(&items, mapping.ID, batch.ID, maxDigestBatchItems); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	if _, err := tx.Stmtx(m.q.UpdateScionDigestBatchCount).Exec(batch.ID, len(items)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	batch.CommentCount = len(items)
	return &batch, nil
}

func (m *Manager) getScionDigestActiveBatch(mappingID int64) (*models.ScionDigestBatch, error) {
	var batch models.ScionDigestBatch
	if err := m.q.GetScionDigestActiveBatch.Get(&batch, mappingID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &batch, nil
}

func (m *Manager) claimScionDigestBatch(id int64) (*models.ScionDigestBatch, error) {
	var batch models.ScionDigestBatch
	if err := m.q.ClaimScionDigestBatch.Get(&batch, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &batch, nil
}

func (m *Manager) getScionDigestBatchItems(batchID int64) ([]models.ScionDigestItem, error) {
	items := []models.ScionDigestItem{}
	if err := m.q.GetScionDigestBatchItems.Select(&items, batchID); err != nil {
		return nil, err
	}
	return items, nil
}

type scionDigestBatchMessage struct {
	ID     int    `db:"id"`
	UUID   string `db:"uuid"`
	Status string `db:"status"`
}

func (m *Manager) getScionDigestBatchMessage(conversationUUID string, batchID int64) (*scionDigestBatchMessage, error) {
	var message scionDigestBatchMessage
	if err := m.q.GetScionDigestBatchMessage.Get(&message, conversationUUID, strconv.FormatInt(batchID, 10)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &message, nil
}

func (m *Manager) getMessageStatusByUUID(uuid string) (string, error) {
	var status string
	if err := m.q.GetMessageStatusByUUID.Get(&status, uuid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return status, nil
}

func (m *Manager) linkScionDigestMedia(messageID, uploadedBy int, media []mmodels.Media) error {
	uuids := make([]string, 0, len(media))
	for _, md := range media {
		if md.UUID != "" {
			uuids = append(uuids, md.UUID)
		}
	}
	if len(uuids) == 0 {
		return nil
	}
	_, err := m.q.LinkScionDigestMedia.Exec(messageID, pq.Array(uuids), uploadedBy)
	return err
}

func (m *Manager) updateScionDigestBatchStatus(id int64, status string, messageUUID null.String, lastError string, nextAttemptAt null.Time, claimedAt null.Time, summary string) (*models.ScionDigestBatch, error) {
	var batch models.ScionDigestBatch
	if err := m.q.UpdateScionDigestBatchStatus.Get(
		&batch,
		id,
		status,
		messageUUID,
		lastError,
		nextAttemptAt,
		claimedAt,
		summary,
	); err != nil {
		return nil, err
	}
	return &batch, nil
}

// finishScionDigestBatch updates the batch and its items in one transaction so
// a failure cannot leave items stuck in batched after the batch is finished.
func (m *Manager) finishScionDigestBatch(id int64, status string, messageUUID null.String, lastError string, nextAttemptAt null.Time, claimedAt null.Time, summary, itemStatus, skipReason string) (*models.ScionDigestBatch, error) {
	tx, err := m.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var batch models.ScionDigestBatch
	if err := tx.Stmtx(m.q.UpdateScionDigestBatchStatus).Get(
		&batch,
		id,
		status,
		messageUUID,
		lastError,
		nextAttemptAt,
		claimedAt,
		summary,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Stmtx(m.q.UpdateScionDigestItemsStatus).Exec(id, itemStatus, skipReason); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &batch, nil
}

func (m *Manager) updateScionDigestItemStatus(id int64, status, skipReason string) error {
	_, err := m.q.UpdateScionDigestItemStatus.Exec(id, status, skipReason)
	return err
}

func (m *Manager) cancelScionDigestPending(mappingID int64) error {
	_, err := m.q.CancelScionDigestPending.Exec(mappingID)
	return err
}

func (m *Manager) skipScionDigestPending(mappingID int64, reason string) error {
	_, err := m.q.SkipScionDigestPendingItems.Exec(mappingID, reason)
	return err
}

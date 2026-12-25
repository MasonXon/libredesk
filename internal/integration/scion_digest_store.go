package integration

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/jmoiron/sqlx"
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

func (m *Manager) listScionDigestPendingItems(mappingID int64) ([]models.ScionDigestItem, error) {
	items := []models.ScionDigestItem{}
	if err := m.q.ListScionDigestPendingItems.Select(&items, mappingID); err != nil {
		return nil, err
	}
	return items, nil
}

// createScionDigestBatch is test-only: it builds legacy in-flight batches so
// the compatibility path stays covered. Production batches use
// createScionSummaryBatch.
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

// createScionSummaryBatch records the issue-level markers, inserts the summary
// batch, and attaches every pending comment in one transaction so a crash
// cannot leave a marker without a batch or pending comments without a batch.
func (m *Manager) createScionSummaryBatch(cfg Config, mapping models.ScionIssue, issue scionIssue, stats models.ScionDigestPendingStats, reason, labelSig string, snapshot scionSummarySnapshot) (*models.ScionDigestBatch, error) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	token := fmt.Sprintf("%d:%d", stats.MinCommentID.Int64, stats.MaxCommentID.Int64)
	if scionSummaryIssueTrigger(reason) {
		token, err = newClaimToken()
		if err != nil {
			return nil, err
		}
	}
	idempotencyKey := fmt.Sprintf("scion:%d:%s:%s", mapping.ID, reason, token)
	firstCommentAt, lastCommentAt := scionSummaryTimes(issue, snapshot.Comments, time.Now().UTC())

	tx, err := m.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	handled, err := m.acknowledgeScionSummaryRules(tx, cfg, mapping, issue, reason, labelSig)
	if err != nil || !handled {
		return nil, err
	}

	var batch models.ScionDigestBatch
	if err := tx.Stmtx(m.q.InsertScionSummaryBatch).Get(
		&batch,
		cfg.ID,
		mapping.ID,
		mapping.ConversationUUID,
		mapping.RuleID,
		mapping.Repo,
		mapping.IssueNumber,
		reason,
		idempotencyKey,
		len(snapshot.Comments),
		firstCommentAt,
		lastCommentAt,
		raw,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			var existing models.ScionDigestBatch
			if lookupErr := tx.Stmtx(m.q.GetScionDigestBatchByKey).Get(&existing, idempotencyKey); lookupErr != nil {
				if errors.Is(lookupErr, sql.ErrNoRows) {
					return nil, nil
				}
				return nil, lookupErr
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			return nil, nil
		}
		return nil, err
	}

	var items []models.ScionDigestItem
	if err := tx.Stmtx(m.q.AttachScionDigestItemsAll).Select(&items, mapping.ID, batch.ID); err != nil {
		return nil, err
	}
	if _, err := tx.Stmtx(m.q.UpdateScionDigestBatchCount).Exec(batch.ID, len(snapshot.Comments)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	batch.CommentCount = len(snapshot.Comments)
	return &batch, nil
}

func (m *Manager) acknowledgeScionSummaryIssueRules(cfg Config, mapping models.ScionIssue, issue scionIssue, reason, labelSig string) (bool, error) {
	tx, err := m.db.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	handled, err := m.acknowledgeScionSummaryRules(tx, cfg, mapping, issue, reason, labelSig)
	if err != nil || !handled {
		return handled, err
	}
	return true, tx.Commit()
}

func (m *Manager) acknowledgeScionSummaryRules(tx *sqlx.Tx, cfg Config, mapping models.ScionIssue, issue scionIssue, reason, labelSig string) (bool, error) {
	closeMatched := cfg.ScionDigest.FlushOnClose && issue.State == "closed" && mapping.CloseSummaryKey == ""
	reopenMatched := cfg.ScionDigest.FlushOnReopen && mapping.IssueState == "closed" && issue.State == "open" && mapping.ReopenSummaryKey == ""
	labelMatched := labelSig != "" && mapping.LabelSummaryKey != labelSig

	var claimedID int64
	switch reason {
	case "close":
		if err := tx.Stmtx(m.q.MarkScionCloseSummaryHandled).Get(&claimedID, mapping.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			return false, err
		}
	case "state_change":
		if err := tx.Stmtx(m.q.MarkScionReopenSummaryHandled).Get(&claimedID, mapping.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			return false, err
		}
	case "label":
		if err := tx.Stmtx(m.q.SetScionLabelSummaryKey).Get(&claimedID, mapping.ID, labelSig); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			return false, err
		}
	}
	if reason != "close" && closeMatched {
		if _, err := tx.Stmtx(m.q.MarkScionCloseSummaryHandled).Exec(mapping.ID); err != nil {
			return false, err
		}
	}
	if reason != "state_change" && reopenMatched {
		if _, err := tx.Stmtx(m.q.MarkScionReopenSummaryHandled).Exec(mapping.ID); err != nil {
			return false, err
		}
	}
	if reason != "label" && labelMatched {
		if _, err := tx.Stmtx(m.q.SetScionLabelSummaryKey).Exec(mapping.ID, labelSig); err != nil {
			return false, err
		}
	}
	if labelSig == "" && mapping.LabelSummaryKey != "" {
		if _, err := tx.Stmtx(m.q.ClearScionLabelSummaryKey).Exec(mapping.ID); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (m *Manager) setScionLabelSummaryKey(mappingID int64, sig string) error {
	_, err := m.q.SetScionLabelSummaryKey.Exec(mappingID, sig)
	return err
}

func (m *Manager) clearScionLabelSummaryKey(mappingID int64) error {
	_, err := m.q.ClearScionLabelSummaryKey.Exec(mappingID)
	return err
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

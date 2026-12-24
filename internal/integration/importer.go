package integration

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
)

// markdownImageRE matches a Markdown image: ![alt](url).
var markdownImageRE = regexp.MustCompile(`!\[([^\]]*)\]\(\s*([^)\s]+)\s*\)`)

var gitlabMarkdownImageRE = regexp.MustCompile(`!\[([^\]]*)\]\(\s*(/uploads/[^)\s]+)\s*\)`)

var appInlineImageURLRE = regexp.MustCompile(`^/uploads/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// markdownImagesToHTML rewrites Markdown images as HTML img tags so the
// message bubble renders them. The input is expected to be HTML-escaped
// already, so the alt text and the URL are safe to put into attributes.
func markdownImagesToHTML(text string) string {
	return markdownImageRE.ReplaceAllStringFunc(text, func(match string) string {
		parts := markdownImageRE.FindStringSubmatch(match)
		rawURL := parts[2]
		parsed, err := url.Parse(rawURL)
		if err != nil || (!appInlineImageURLRE.MatchString(rawURL) &&
			((parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "")) {
			return match
		}
		return fmt.Sprintf(`<img src="%s" alt="%s">`, rawURL, parts[1])
	})
}

// stageGitLabImages downloads project-relative uploads into private inline
// media and replaces them with stable app-relative image URLs.
func (m *Manager) stageGitLabImages(ctx context.Context, gl *gitlabClient, project, text string, actorUserID int) (string, []mmodels.Media) {
	var media []mmodels.Media
	seen := make(map[string]bool)
	stagedURL := make(map[string]string)

	rewritten := gitlabMarkdownImageRE.ReplaceAllStringFunc(text, func(match string) string {
		parts := gitlabMarkdownImageRE.FindStringSubmatch(match)
		rawURL := parts[2]
		if seen[rawURL] {
			if replacement := stagedURL[rawURL]; replacement != "" {
				return strings.Replace(match, rawURL, replacement, 1)
			}
			return match
		}
		seen[rawURL] = true

		download, err := gl.downloadUpload(ctx, project, rawURL)
		if err != nil {
			m.lo.Warn("skipping GitLab upload image download", "project", project, "path", rawURL, "error", err)
			return match
		}
		uploaded, err := m.media.UploadInlineImage(download.fileName, download.contentType, download.data, actorUserID)
		if err != nil {
			m.lo.Warn("skipping GitLab upload image storage", "project", project, "path", rawURL, "error", err)
			return match
		}
		media = append(media, uploaded)
		stagedURL[rawURL] = "/uploads/" + uploaded.UUID
		return strings.Replace(match, rawURL, stagedURL[rawURL], 1)
	})
	return rewritten, media
}

func (m *Manager) stageScionImages(ctx context.Context, sc *scionClient, text string, actorUserID int) (string, []mmodels.Media) {
	if m.media == nil {
		return text, nil
	}

	var media []mmodels.Media
	seen := make(map[string]bool)
	stagedURL := make(map[string]string)

	rewritten := markdownImageRE.ReplaceAllStringFunc(text, func(match string) string {
		parts := markdownImageRE.FindStringSubmatch(match)
		rawURL := parts[2]
		path, ok := scionAttachmentPath(rawURL)
		if !ok {
			return match
		}
		if seen[rawURL] {
			if replacement := stagedURL[rawURL]; replacement != "" {
				return strings.Replace(match, rawURL, replacement, 1)
			}
			return match
		}
		seen[rawURL] = true

		download, err := sc.downloadAttachment(ctx, path)
		if err != nil {
			m.lo.Warn("skipping Scion attachment image download", "path", path, "error", err)
			return match
		}
		uploaded, err := m.media.UploadInlineImage(download.fileName, download.contentType, download.data, actorUserID)
		if err != nil {
			m.lo.Warn("skipping Scion attachment image storage", "path", path, "error", err)
			return match
		}
		media = append(media, uploaded)
		stagedURL[rawURL] = "/uploads/" + uploaded.UUID
		return strings.Replace(match, rawURL, stagedURL[rawURL], 1)
	})
	return rewritten, media
}

// importGitLabNote writes a GitLab note into the conversation, as a customer
// reply when mailing the customer is enabled, otherwise as a private note.
func (m *Manager) importGitLabNote(ctx context.Context, cfg Config, mapping models.GitLabIssue, author, text, url string) error {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return err
	}
	actor, err := m.systemUser()
	if err != nil {
		return err
	}

	safe, findings := m.redactComment(ctx, cfg, text)
	if safe == "" {
		return nil
	}
	if author == "" {
		author = "unknown"
	}

	gl := newGitLabClient(cfg, mapping.Project)
	staged, media := m.stageGitLabImages(ctx, gl, mapping.Project, safe, actor.ID)
	body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(staged)), "\n", "<br/>")
	meta := redactionMeta(cfg)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["source_label"] = author + " 在 GitLab 评论"
	meta["source_url"] = url

	var to []string
	if cfg.MailCustomer && conv.Contact.Email.Valid && conv.Contact.Email.String != "" {
		to = []string{conv.Contact.Email.String}
	}
	if len(to) > 0 {
		_, err = m.convo.QueueReply(media, conv.InboxID, actor.ID, conv.ContactID, conv.UUID, body, to, nil, nil, "", meta)
	} else {
		_, err = m.convo.SendPrivateNoteWithMeta(media, actor.ID, conv.UUID, body, nil, meta)
	}
	if err != nil {
		return err
	}

	m.auditRedaction(actor, conv.UUID, findings, fmt.Sprintf("GitLab issue #%d", mapping.IssueIID))
	return nil
}

// importGitHubComment writes a GitHub issue comment into the conversation, as a
// customer reply when mailing the customer is enabled, otherwise as a private
// note. GitHub noreply addresses are never mailed.
func (m *Manager) importGitHubComment(ctx context.Context, cfg Config, mapping models.GitHubIssue, author, text, url string) error {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return err
	}
	actor, err := m.systemUser()
	if err != nil {
		return err
	}

	safe, findings := m.redactComment(ctx, cfg, text)
	if safe == "" {
		return nil
	}
	if author == "" {
		author = "unknown"
	}

	body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(safe)), "\n", "<br/>")
	meta := redactionMeta(cfg)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["source_label"] = fmt.Sprintf("GitHub %s#%d %s评论", mapping.Repo, mapping.IssueNumber, author)
	meta["source_url"] = url

	var to []string
	if cfg.MailCustomer && conv.Contact.Email.Valid && conv.Contact.Email.String != "" &&
		!strings.HasSuffix(strings.ToLower(conv.Contact.Email.String), "@users.noreply.github.com") {
		to = []string{conv.Contact.Email.String}
	}
	if len(to) > 0 {
		_, err = m.convo.QueueReply(nil, conv.InboxID, actor.ID, conv.ContactID, conv.UUID, body, to, nil, nil, "", meta)
	} else {
		_, err = m.convo.SendPrivateNoteWithMeta(nil, actor.ID, conv.UUID, body, nil, meta)
	}
	if err != nil {
		return err
	}

	m.auditRedaction(actor, mapping.ConversationUUID, findings, fmt.Sprintf("GitHub %s#%d 评论", mapping.Repo, mapping.IssueNumber))
	return nil
}

// notifyIssueClosed records that the external issue was closed and optionally
// closes the conversation.
func (m *Manager) notifyIssueClosed(cfg Config, mapping models.GitLabIssue, issueURL string, closeConversation bool) error {
	actor, err := m.systemUser()
	if err != nil {
		return err
	}
	note := fmt.Sprintf("GitLab issue #%d 已关闭：%s", mapping.IssueIID, html.EscapeString(issueURL))
	if _, err := m.convo.SendPrivateNote(nil, actor.ID, mapping.ConversationUUID, note, nil); err != nil {
		return err
	}
	if cfg.CloseOnClose && closeConversation {
		return m.closeConversation(cfg, mapping.ConversationUUID, actor)
	}
	return nil
}

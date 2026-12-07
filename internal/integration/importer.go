package integration

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/abhinavxd/libredesk/internal/integration/models"
)

// markdownImageRE matches a Markdown image: ![alt](url).
var markdownImageRE = regexp.MustCompile(`!\[([^\]]*)\]\(\s*([^)\s]+)\s*\)`)

// markdownImagesToHTML rewrites Markdown images as HTML img tags so the
// message bubble renders them. The input is expected to be HTML-escaped
// already, so the alt text and the URL are safe to put into attributes.
func markdownImagesToHTML(text string) string {
	return markdownImageRE.ReplaceAllStringFunc(text, func(match string) string {
		parts := markdownImageRE.FindStringSubmatch(match)
		rawURL := parts[2]
		parsed, err := url.Parse(rawURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return match
		}
		return fmt.Sprintf(`<img src="%s" alt="%s">`, rawURL, parts[1])
	})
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

	safe, findings := m.redactText(ctx, cfg, text)
	if safe == "" {
		return nil
	}
	if author == "" {
		author = "unknown"
	}

	body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(safe)), "\n", "<br/>")
	label := redactionLabel(cfg)
	content := fmt.Sprintf("%s 在 GitLab 评论%s：<br/><br/>%s",
		html.EscapeString(author), label, body)
	if url != "" {
		content += fmt.Sprintf("<br/><br/>来源：%s", html.EscapeString(url))
	}

	var to []string
	if cfg.MailCustomer && conv.Contact.Email.Valid && conv.Contact.Email.String != "" {
		to = []string{conv.Contact.Email.String}
	}
	if len(to) > 0 {
		_, err = m.convo.QueueReply(nil, conv.InboxID, actor.ID, conv.ContactID, conv.UUID, content, to, nil, nil, "", redactionMeta(cfg))
	} else {
		_, err = m.convo.SendPrivateNote(nil, actor.ID, conv.UUID, content, nil)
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

	safe, findings := m.redactText(ctx, cfg, text)
	if safe == "" {
		return nil
	}
	if author == "" {
		author = "unknown"
	}

	body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(safe)), "\n", "<br/>")
	content := fmt.Sprintf("GitHub %s#%d 评论%s：%s<br/><br/>%s<br/><br/>来源：%s",
		html.EscapeString(mapping.Repo),
		mapping.IssueNumber,
		redactionLabel(cfg),
		html.EscapeString(author),
		body,
		html.EscapeString(url))

	var to []string
	if cfg.MailCustomer && conv.Contact.Email.Valid && conv.Contact.Email.String != "" &&
		!strings.HasSuffix(strings.ToLower(conv.Contact.Email.String), "@users.noreply.github.com") {
		to = []string{conv.Contact.Email.String}
	}
	if len(to) > 0 {
		_, err = m.convo.QueueReply(nil, conv.InboxID, actor.ID, conv.ContactID, conv.UUID, content, to, nil, nil, "", redactionMeta(cfg))
	} else {
		_, err = m.convo.SendPrivateNote(nil, actor.ID, conv.UUID, content, nil)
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

package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/abhinavxd/libredesk/internal/attachment"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/portalform"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/knadh/go-i18n"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type portalTicketDTO struct {
	ReferenceNumber   string `json:"reference_number"`
	Subject           string `json:"subject"`
	StatusLabel       string `json:"status_label"`
	StatusKey         string `json:"status_key"`
	StatusClass       string `json:"status_class"`
	CreatedAt         string `json:"created_at"`
	LastActivityAt    string `json:"last_activity_at"`
	ReplyCount        int    `json:"reply_count"`
	UnreadCount       int    `json:"unread_count"`
	Priority          string `json:"priority,omitempty"`
	AssigneeName      string `json:"assignee_name,omitempty"`
	AssigneeFirstName string `json:"assignee_first_name,omitempty"`
	AssigneeLastName  string `json:"assignee_last_name,omitempty"`
}

type portalMessageDTO struct {
	ID            int                    `json:"id"`
	AuthorName    string                 `json:"author_name"`
	IsAgent       bool                   `json:"is_agent"`
	CreatedAt     string                 `json:"created_at"`
	ContentType   string                 `json:"content_type"`
	HTML          string                 `json:"html,omitempty"`
	Text          string                 `json:"text,omitempty"`
	HasQuoted     bool                   `json:"has_quoted"`
	GroupWithPrev bool                   `json:"group_with_prev"`
	GroupWithNext bool                   `json:"group_with_next"`
	Attachments   attachment.Attachments `json:"attachments"`
}

type portalTicketDetailDTO struct {
	portalTicketDTO
	CSATWidgetURL string             `json:"csat_widget_url,omitempty"`
	Messages      []portalMessageDTO `json:"messages"`
	Page          int                `json:"page"`
	TotalPages    int                `json:"total_pages"`
}

type portalFormFieldDTO struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type portalFormDTO struct {
	ID         int                  `json:"id"`
	Name       string               `json:"name"`
	AskSubject bool                 `json:"ask_subject"`
	Fields     []portalFormFieldDTO `json:"fields"`
}

func handlePortalDataConfig(r *fastglue.Request) error {
	app := r.Context.(*App)
	consts := app.consts.Load().(*constants)
	maxFiles, maxSizeMB := portalAttachmentLimits(consts)
	languages := make([]map[string]string, 0)
	for _, lang := range portalLanguages(app) {
		languages = append(languages, map[string]string{"code": lang.Code, "name": lang.Name})
	}
	_, inboxReady := portalTicketInbox(app)
	return r.SendEnvelope(map[string]any{
		"enabled":                   consts.PortalEnabled,
		"can_create":                inboxReady && !consts.PortalTicketsFromArticleOnly,
		"tickets_from_article_only": consts.PortalTicketsFromArticleOnly,
		"max_attachments":           maxFiles,
		"max_attachment_size_mb":    maxSizeMB,
		"form_id":                   consts.PortalFormID,
		"languages":                 languages,
	})
}

func handlePortalDataTickets(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		lcl       = portalI18n(app, r)
		filter    = string(r.RequestCtx.QueryArgs().Peek("status"))
		page      = parsePageNumber(string(r.RequestCtx.QueryArgs().Peek("page")))
	)
	if filter != "open" && filter != "resolved" {
		filter = ""
	}
	conversations, total, err := app.conversation.GetContactPortalConversations(contactID, filter, page, portalTicketsPageSize)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	loc := portalTimezone(app)
	rows := make([]portalTicketDTO, 0, len(conversations))
	for _, c := range conversations {
		rows = append(rows, portalConversationToDTO(lcl, app.consts.Load().(*constants), loc, c))
	}
	totalPages := (total + portalTicketsPageSize - 1) / portalTicketsPageSize
	return r.SendEnvelope(map[string]any{
		"tickets":     rows,
		"total":       total,
		"page":        page,
		"total_pages": totalPages,
		"can_create":  portalTicketInboxReady(app) && !app.consts.Load().(*constants).PortalTicketsFromArticleOnly,
	})
}

// handlePortalDataSearch returns the signed-in contact's own tickets matching the query.
func handlePortalDataSearch(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		lcl       = portalI18n(app, r)
		query     = strings.TrimSpace(string(r.RequestCtx.QueryArgs().Peek("query")))
		limit, _  = strconv.Atoi(string(r.RequestCtx.QueryArgs().Peek("limit")))
	)
	rows := make([]portalTicketDTO, 0)
	if query != "" {
		if err := validateSearchQuery(app, query); err != nil {
			return sendErrorEnvelope(r, err)
		}
		conversations, err := app.conversation.SearchContactPortalConversations(contactID, query, limit)
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
		loc := portalTimezone(app)
		for _, c := range conversations {
			rows = append(rows, portalConversationToDTO(lcl, app.consts.Load().(*constants), loc, c))
		}
	}
	return r.SendEnvelope(map[string]any{"tickets": rows})
}

func handlePortalDataTicket(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
	)
	conversation, err := getPortalConversation(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, lcl.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}
	page := parsePageNumber(string(r.RequestCtx.QueryArgs().Peek("page")))
	private := false
	messages, _, err := app.conversation.GetConversationMessages(conversation.UUID, page, portalMessagesPageSize, &private, []string{cmodels.MessageIncoming, cmodels.MessageOutgoing})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	slices.SortFunc(messages, func(a, b cmodels.Message) int { return a.CreatedAt.Compare(b.CreatedAt) })

	loc := portalTimezone(app)
	views := make([]portalMessageDTO, 0, len(messages))
	var latest time.Time
	latestSet := false
	for i, msg := range messages {
		// Continuity emails are system copies of the thread, not customer-visible replies.
		if msg.IsContinuityMessage() {
			continue
		}
		app.conversation.SignAttachmentURLs(msg.Attachments)
		view := portalMessageDTO{
			ID:            msg.ID,
			AuthorName:    portalAuthorName(lcl, msg),
			IsAgent:       msg.SenderType == cmodels.SenderTypeAgent,
			CreatedAt:     msg.CreatedAt.In(loc).Format(time.RFC3339),
			ContentType:   msg.ContentType,
			GroupWithPrev: i > 0 && portalCanGroup(messages[i-1], msg),
			GroupWithNext: i < len(messages)-1 && portalCanGroup(msg, messages[i+1]),
			Attachments:   msg.Attachments,
		}
		if msg.ContentType == cmodels.ContentTypeHTML {
			resolveQuotedCIDs(app, &msg)
			resolveAttachmentCIDs(&msg, app.consts.Load().(*constants).AppBaseURL)
			view.HTML = portalHTMLPolicy.Sanitize(msg.Content)
			view.HasQuoted = portalContainsQuoteMarkers(msg.Content)
		} else {
			view.Text = msg.Content
		}
		views = append(views, view)
		if !latestSet || msg.CreatedAt.After(latest) {
			latest = msg.CreatedAt
			latestSet = true
		}
	}

	totalPages := 1
	if len(messages) > 0 {
		totalPages = (messages[0].Total + portalMessagesPageSize - 1) / portalMessagesPageSize
	}
	detail := portalTicketDetailDTO{
		portalTicketDTO: portalTicketToDTO(lcl, app.consts.Load().(*constants), loc, conversation),
		CSATWidgetURL:   portalCSATWidgetURL(app, conversation.ID),
		Messages:        views,
		Page:            page,
		TotalPages:      totalPages,
	}
	if page == 1 && latestSet {
		if err := app.conversation.MarkPortalConversationRead(conversation.UUID, conversation.ContactID, latest); err != nil {
			app.lo.Error("error marking portal ticket read", "conversation_uuid", conversation.UUID, "error", err)
		} else if app.portalHub != nil {
			app.portalHub.NotifyList(conversation.ContactID, conversation.ReferenceNumber, wsmodels.PortalEventRead)
		}
	}
	return r.SendEnvelope(detail)
}

func handlePortalDataCreateTicket(r *fastglue.Request) error {
	var (
		app           = r.Context.(*App)
		contactID     = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		lcl           = portalI18n(app, r)
		subject       = strings.TrimSpace(string(r.RequestCtx.FormValue("subject")))
		message       = strings.TrimSpace(string(r.RequestCtx.FormValue("message")))
		articleSlug   = strings.TrimSpace(string(r.RequestCtx.FormValue("article")))
		articleLocale = strings.TrimSpace(string(r.RequestCtx.FormValue("article_locale")))
		article       = portalArticle(app, articleSlug, articleLocale)
	)
	if app.consts.Load().(*constants).PortalTicketsFromArticleOnly && article.ID == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, lcl.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}
	form, err := portalTicketForm(app, article)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !form.AskSubject {
		subject = article.Title
		if subject == "" {
			subject = form.Name
		}
	}
	fail := func(status int, errType fastglue.ErrorType, msg string) error {
		return r.SendErrorEnvelope(status, msg, nil, errType)
	}

	inboxRecord, ok := portalTicketInbox(app)
	if !ok {
		return fail(fasthttp.StatusInternalServerError, envelope.GeneralError, lcl.T("portal.newTicketUnavailable"))
	}
	inboxID := inboxRecord.ID

	attachments, errKey := portalFormAttachments(r)
	if errKey != "" {
		return fail(fasthttp.StatusBadRequest, envelope.InputError, portalAttachmentError(app, lcl, errKey))
	}
	switch {
	case subject == "":
		errKey = "portal.emptySubject"
	case utf8.RuneCountInString(subject) > portalMaxSubjectLength:
		errKey = "portal.subjectTooLong"
	case message == "":
		errKey = "portal.emptyMessage"
	case utf8.RuneCountInString(message) > maxChatMessageLength:
		errKey = "portal.messageTooLong"
	}
	if errKey != "" {
		return fail(fasthttp.StatusBadRequest, envelope.InputError, lcl.T(errKey))
	}

	attrs, headerLines, errKey, fieldLabel := portalFormAnswers(r, form)
	if errKey != "" {
		return fail(fasthttp.StatusBadRequest, envelope.InputError, lcl.Ts(errKey, "name", fieldLabel))
	}
	if articleTitle := article.Title; articleTitle != "" {
		headerLines = append(headerLines, [2]string{lcl.Tc("globals.terms.article", 1), articleTitle})
	}
	if block := portalform.RenderHeaderBlock(headerLines); block != "" {
		message = block + "\n" + message
	}

	meta := map[string]any{
		"ip":         httputil.ClientIP(r.RequestCtx, app.clientIPHeader),
		"user_agent": string(r.RequestCtx.Request.Header.Peek("User-Agent")),
	}
	msg := cmodels.Message{
		InboxID:     inboxID,
		SenderID:    contactID,
		Type:        cmodels.MessageIncoming,
		SenderType:  cmodels.SenderTypeContact,
		Status:      cmodels.MessageStatusReceived,
		Content:     message,
		ContentType: cmodels.ContentTypeText,
		Private:     false,
		Attachments: attachments,
	}
	created, err := app.conversation.CreatePortalTicket(msg, subject, meta, attrs, maxChatConversationsPerContact, chatConversationRateLimitWindow)
	if err != nil {
		app.lo.Error("error creating portal ticket", "contact_id", contactID, "inbox_id", inboxID, "error", err)
		if e, ok := errors.AsType[envelope.Error](err); ok && e.ErrorType == envelope.RateLimitError {
			return fail(fasthttp.StatusTooManyRequests, envelope.RateLimitError, lcl.T("globals.messages.tooManyRequests"))
		}
		return sendErrorEnvelope(r, err)
	}
	conversation, err := app.conversation.GetConversation(0, created.ConversationUUID, "")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{
		"reference_number": conversation.ReferenceNumber,
		"redirect_to":      "/portal/tickets/" + conversation.ReferenceNumber,
	})
}

func handlePortalDataReply(r *fastglue.Request) error {
	var (
		app     = r.Context.(*App)
		lcl     = portalI18n(app, r)
		message = strings.TrimSpace(string(r.RequestCtx.FormValue("message")))
	)
	conversation, err := getPortalConversation(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, lcl.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}
	attachments, errKey := portalFormAttachments(r)
	if errKey != "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, portalAttachmentError(app, lcl, errKey), nil, envelope.InputError)
	}
	switch {
	case message == "" && len(attachments) == 0:
		errKey = "portal.emptyMessage"
	case utf8.RuneCountInString(message) > maxChatMessageLength:
		errKey = "portal.messageTooLong"
	}
	if errKey != "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T(errKey), nil, envelope.InputError)
	}

	msg := cmodels.Message{
		ConversationUUID: conversation.UUID,
		ConversationID:   conversation.ID,
		SenderID:         conversation.ContactID,
		Type:             cmodels.MessageIncoming,
		SenderType:       cmodels.SenderTypeContact,
		Status:           cmodels.MessageStatusReceived,
		Content:          message,
		ContentType:      cmodels.ContentTypeText,
		Private:          false,
		Attachments:      attachments,
	}
	if conversation.InboxChannel == inbox.ChannelEmail {
		cc, err := app.conversation.GetPortalReplyCC(conversation.ID)
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
		msg.Meta, _ = json.Marshal(map[string]any{"cc": cc})
	}
	if _, err := app.conversation.ProcessIncomingPortalMessage(msg, false); err != nil {
		app.lo.Error("error processing portal reply", "conversation_uuid", conversation.UUID, "error", err)
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"reference_number": conversation.ReferenceNumber})
}

func handlePortalDataRead(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
	)
	conversation, err := getPortalConversation(r)
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, lcl.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}
	private := false
	messages, _, err := app.conversation.GetConversationMessages(conversation.UUID, 1, portalMessagesPageSize, &private, []string{cmodels.MessageIncoming, cmodels.MessageOutgoing})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	var latest time.Time
	for _, msg := range messages {
		if msg.IsContinuityMessage() {
			continue
		}
		if msg.CreatedAt.After(latest) {
			latest = msg.CreatedAt
		}
	}
	if !latest.IsZero() {
		if err := app.conversation.MarkPortalConversationRead(conversation.UUID, conversation.ContactID, latest); err != nil {
			return sendErrorEnvelope(r, err)
		}
		if app.portalHub != nil {
			app.portalHub.NotifyList(conversation.ContactID, conversation.ReferenceNumber, wsmodels.PortalEventRead)
		}
	}
	return r.SendEnvelope(true)
}

func handlePortalDataForm(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
	)
	id, err := strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	if err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}
	form, err := app.portalForm.GetForCustomer(id)
	if err != nil {
		if e, ok := errors.AsType[envelope.Error](err); ok && e.ErrorType == envelope.NotFoundError {
			return r.SendErrorEnvelope(fasthttp.StatusNotFound, lcl.T("globals.messages.notFound"), nil, envelope.NotFoundError)
		}
		return sendErrorEnvelope(r, err)
	}
	out := portalFormDTO{ID: form.ID, Name: form.Name, AskSubject: form.AskSubject, Fields: make([]portalFormFieldDTO, 0, len(form.Fields))}
	for _, f := range form.Fields {
		out.Fields = append(out.Fields, portalFormFieldDTO{
			Key: f.Key, Label: f.Label, Type: f.Type, Required: f.Required, Placeholder: f.Placeholder, Options: f.Options,
		})
	}
	return r.SendEnvelope(out)
}

func portalConversationToDTO(lcl *i18n.I18n, consts *constants, loc *time.Location, c cmodels.PortalConversation) portalTicketDTO {
	lastActivity := c.CreatedAt
	if c.LastInteractionAt.Valid {
		lastActivity = c.LastInteractionAt.Time
	}
	label, class := portalStatusLabel(lcl, consts, c.StatusCategory, c.LastInteractionSender.String)
	return portalTicketDTO{
		ReferenceNumber: c.ReferenceNumber,
		Subject:         portalSubject(lcl, c.Subject.String),
		StatusLabel:     label,
		StatusKey:       class,
		StatusClass:     class,
		CreatedAt:       c.CreatedAt.In(loc).Format(time.RFC3339),
		LastActivityAt:  lastActivity.In(loc).Format(time.RFC3339),
		ReplyCount:      c.ReplyCount,
		UnreadCount:     c.UnreadMessageCount,
	}
}

func portalTicketToDTO(lcl *i18n.I18n, consts *constants, loc *time.Location, c cmodels.Conversation) portalTicketDTO {
	lastActivity := c.CreatedAt
	if c.LastInteractionAt.Valid {
		lastActivity = c.LastInteractionAt.Time
	}
	var assignee umodels.ChatUser
	assigneeName := ""
	if err := json.Unmarshal(c.Assignee, &assignee); err == nil {
		assigneeName = strings.TrimSpace(assignee.FirstName + " " + assignee.LastName)
	}
	label, class := portalStatusLabel(lcl, consts, c.StatusCategory.String, c.LastInteractionSender.String)
	return portalTicketDTO{
		ReferenceNumber:   c.ReferenceNumber,
		Subject:           portalSubject(lcl, c.Subject.String),
		StatusLabel:       label,
		StatusKey:         class,
		StatusClass:       class,
		CreatedAt:         c.CreatedAt.In(loc).Format(time.RFC3339),
		LastActivityAt:    lastActivity.In(loc).Format(time.RFC3339),
		Priority:          strings.TrimSpace(c.Priority.String),
		AssigneeName:      assigneeName,
		AssigneeFirstName: assignee.FirstName,
		AssigneeLastName:  assignee.LastName,
	}
}

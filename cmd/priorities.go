package main

import (
	"strconv"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
)

type prioritySLAMappingReq struct {
	SLAPolicyID null.Int `json:"sla_policy_id"`
}

// handleGetPriorities returns all priorities.
func handleGetPriorities(r *fastglue.Request) error {
	var app = r.Context.(*App)
	out, err := app.priority.GetAll()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(out)
}

// handleUpdatePriority updates a priority's SLA policy mapping.
func handleUpdatePriority(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = prioritySLAMappingReq{}
	)

	id, err := strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	if err != nil || id == 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}

	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}

	if req.SLAPolicyID.Valid {
		if _, err := app.sla.Get(req.SLAPolicyID.Int); err != nil {
			return sendErrorEnvelope(r, err)
		}
	}

	if err := app.priority.SetSLAPolicy(id, req.SLAPolicyID); err != nil {
		return sendErrorEnvelope(r, err)
	}

	priority, err := app.priority.Get(id)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(priority)
}

package main

import (
	"github.com/abhinavxd/libredesk/internal/ws"
	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/fasthttp/websocket"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

var portalUpgrader = websocket.FastHTTPUpgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	WriteBufferPool: wsWriteBufferPool,
	CheckOrigin:     checkSameOrigin,
	Error:           ErrHandler,
}

func handlePortalWS(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
	)
	if app.portalHub == nil {
		r.RequestCtx.Error("portal websocket unavailable", fasthttp.StatusServiceUnavailable)
		return nil
	}
	err := portalUpgrader.Upgrade(r.RequestCtx, func(conn *websocket.Conn) {
		client := ws.PortalClient{
			ID:   contactID,
			Hub:  app.portalHub,
			Conn: conn,
			Send: make(chan wsmodels.WSMessage, 64),
		}
		app.portalHub.AddClient(&client)
		go client.Listen()
		client.Serve()
	})
	if err != nil {
		app.lo.Error("error upgrading portal tcp connection", "contact_id", contactID, "error", err)
	}
	return nil
}

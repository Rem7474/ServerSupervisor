package ws

import (
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	upssvc "github.com/serversupervisor/server/internal/services/ups"
)

// UPS pushes the state of every UPS each time a poll changes one.
func (h *WSHandler) UPS(c *gin.Context) {
	ctx := c.Request.Context()
	h.serveSnapshot(c, false, []string{events.TopicUPS}, func(conn *websocket.Conn, scope hostscope.Scope, lastHash *string) error {
		list, err := h.db.ListUPS(ctx)
		if err != nil {
			return err
		}
		payload := models.WSUPSSnapshot{Type: "ups", UPS: upssvc.PresentAll(list, scope)}
		raw, changed := snapshotChanged(payload, lastHash)
		if !changed {
			return nil
		}
		return safeWriteRaw(conn, raw)
	})
}

package main

import (
	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
)

func deliveryReceipt(rec *pbcore.Record) map[string]any {
	status := rec.GetString("status")
	return map[string]any{"delivery_id": rec.Id, "status": status, "queued": status == "queued" || status == "sending", "sent": status == "sent"}
}
func (a *App) getFlowDelivery(re *pbcore.RequestEvent) error {
	// Read only the receipt columns; the message payload can be large.
	var row struct {
		ID     string `db:"id"`
		Status string `db:"status"`
		Error  string `db:"error"`
	}
	if err := a.pb.DB().Select("id", "status", "error").From("flow_deliveries").
		Where(dbx.HashExp{"id": pathParam(re, "id")}).One(&row); err != nil {
		return apperr.NotFound("delivery not found")
	}
	status := row.Status
	return okJSON(re, map[string]any{
		"delivery_id": row.ID, "status": status,
		"queued": status == "queued" || status == "sending", "sent": status == "sent",
		"error": row.Error,
	})
}

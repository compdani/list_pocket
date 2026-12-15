// Package delivery persists workflow message intent independently of node replay.
// Ambiguous provider outcomes are never retried automatically.
package delivery

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/flow/queue"
	"github.com/compdani/list_pocket/models"
)

const JobKind = "workflow_delivery"

type Outbox struct {
	App   core.App
	Queue *queue.Queue
	Send  func(models.Message) error
}

func (o *Outbox) Enqueue(key string, msg models.Message) (*core.Record, error) {
	if key == "" {
		return nil, fmt.Errorf("delivery execution key is required")
	}
	var rec *core.Record
	err := o.App.RunInTransaction(func(tx core.App) error {
		existing, err := tx.FindFirstRecordByFilter("flow_deliveries", "execution_key = {:key}", dbx.Params{"key": key})
		if err == nil {
			rec = existing
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		col, err := tx.FindCachedCollectionByNameOrId("flow_deliveries")
		if err != nil {
			return err
		}
		payload, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		rec = core.NewRecord(col)
		rec.Set("execution_key", key)
		rec.Set("message", json.RawMessage(payload))
		rec.Set("status", "queued")
		if err := tx.Save(rec); err != nil {
			return err
		}
		return o.Queue.EnqueueWithApp(tx, JobKind, rec.Id, nil, time.Time{})
	})
	if err != nil {
		return nil, err
	}
	o.Queue.Notify()
	return rec, nil
}
func (o *Outbox) Register() { o.Queue.Handle(JobKind, o.dispatch) }

// Recover also requeues ambiguous interrupted attempts so they can be classified.
// Only ids are read: the message payload can be large.
func (o *Outbox) Recover() error {
	var ids []string
	if err := o.App.DB().Select("id").From("flow_deliveries").
		Where(dbx.In("status", "queued", "sending")).Column(&ids); err != nil {
		return err
	}
	for _, id := range ids {
		if err := o.Queue.Enqueue(JobKind, id, nil, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}

// deliveryStatus reads just a delivery's status, without its message payload.
func (o *Outbox) deliveryStatus(id string) (string, error) {
	var status string
	err := o.App.DB().Select("status").From("flow_deliveries").Where(dbx.HashExp{"id": id}).Row(&status)
	return status, err
}

// txMessageID reads the transactional message id stored in a delivery's
// payload without decoding the whole message.
func (o *Outbox) txMessageID(id string) (string, error) {
	var txID string
	err := o.App.DB().NewQuery(`SELECT COALESCE(json_extract(message, '$.TxMessage.id'), '') FROM flow_deliveries WHERE id = {:id}`).
		Bind(dbx.Params{"id": id}).Row(&txID)
	return txID, err
}

func (o *Outbox) dispatch(ctx context.Context, job queue.Job) error {
	status, err := o.deliveryStatus(job.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch status {
	case "sent", "ambiguous", "failed":
		return nil
	}
	rec, err := o.App.FindRecordById("flow_deliveries", job.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch rec.GetString("status") {
	case "sent", "ambiguous", "failed":
		return nil
	case "sending":
		rec.Set("status", "ambiguous")
		rec.Set("error", "Previous delivery attempt has an unknown provider outcome; manual reconciliation required")
		return o.saveReceiptLookup(rec)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var msg models.Message
	if err := rec.UnmarshalJSONField("message", &msg); err != nil {
		return err
	}
	txID := ""
	if msg.TxMessage != nil {
		txID = msg.TxMessage.RecordID
	}
	rec.Set("status", "sending")
	if err := o.App.Save(rec); err != nil {
		return err
	}
	// From here, even an error may follow provider acceptance. Do not duplicate.
	if err := o.Send(msg); err != nil {
		if errors.Is(err, models.ErrNotAttempted) {
			rec.Set("status", "queued")
			rec.Set("error", err.Error())
			if saveErr := o.saveReceipt(rec, txID); saveErr != nil {
				return saveErr
			}
			return err
		}
		rec.Set("status", "ambiguous")
		rec.Set("error", err.Error())
	} else {
		rec.Set("status", "sent")
	}
	return o.saveReceipt(rec, txID)
}

// FinalizeDead persists a terminal receipt before the queue drops exhausted work.
func (o *Outbox) FinalizeDead(job queue.Job, cause error) error {
	status, err := o.deliveryStatus(job.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == "sent" || status == "ambiguous" || status == "failed" {
		return nil
	}
	rec, err := o.App.FindRecordById("flow_deliveries", job.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	status = rec.GetString("status")
	if status == "sent" || status == "ambiguous" || status == "failed" {
		return nil
	}
	if status == "sending" {
		rec.Set("status", "ambiguous")
	} else {
		rec.Set("status", "failed")
	}
	rec.Set("error", cause.Error())
	return o.saveReceiptLookup(rec)
}

// saveReceiptLookup is saveReceipt for paths that haven't decoded the message.
// A failed delivery with an unreadable payload still saves its receipt.
func (o *Outbox) saveReceiptLookup(rec *core.Record) error {
	txID, err := o.txMessageID(rec.Id)
	if err != nil {
		if rec.GetString("status") != "failed" {
			return err
		}
		txID = ""
	}
	return o.saveReceipt(rec, txID)
}

// Receipt and transactional-message projection commit together on every path,
// including dead-letter finalization and recovery of an interrupted attempt.
func (o *Outbox) saveReceipt(rec *core.Record, txMessageID string) error {
	return o.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(rec); err != nil {
			return err
		}
		if txMessageID == "" {
			return nil
		}
		record, err := tx.FindRecordById("transactional_messages", txMessageID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		record.Set("status", rec.GetString("status"))
		record.Set("error", rec.GetString("error"))
		if rec.GetString("status") == "sent" {
			record.Set("sent_at", time.Now().UTC())
		}
		return tx.Save(record)
	})
}

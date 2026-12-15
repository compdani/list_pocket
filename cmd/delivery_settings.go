package main

import (
	"database/sql"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/models"
)

// Only delivery readers share these immutable snapshots. Admin edits and webhook
// handlers continue reading fresh settings. TTL covers out-of-process changes.
type deliverySnapshot[T any] struct {
	mu      sync.Mutex
	value   T
	expires time.Time
}

func deliverySettings[T any](pb *pocketbase.PocketBase, kind string, load func(*pocketbase.PocketBase) (T, error)) T {
	if pb == nil {
		value, _ := load(pb)
		return value
	}
	entry := pb.Store().GetOrSet("delivery:"+kind, func() any { return &deliverySnapshot[T]{} }).(*deliverySnapshot[T])
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if !time.Now().Before(entry.expires) {
		value, err := load(pb)
		// A missing record is a real default. Fail closed on transient errors
		// without caching the failure or reusing potentially revoked credentials.
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return value
		}
		entry.value = value
		entry.expires = time.Now().Add(5 * time.Second)
	}
	return entry.value
}

func deliverySMS(pb *pocketbase.PocketBase) models.TextMessagingSettings {
	return deliverySettings(pb, models.ListPocketSettingsTypeTextMessaging, readTextMessagingSettings)
}

func bindDeliverySettings(pb *pocketbase.PocketBase) {
	invalidate := func(e *pbcore.RecordEvent) error {
		pb.Store().Remove("delivery:" + models.ListPocketSettingsTypeTextMessaging)
		pb.Store().Remove("delivery:" + models.ListPocketSettingsTypeWhatsApp)
		return e.Next()
	}
	pb.OnRecordAfterCreateSuccess("listpocket_settings").BindFunc(invalidate)
	pb.OnRecordAfterUpdateSuccess("listpocket_settings").BindFunc(invalidate)
	pb.OnRecordAfterDeleteSuccess("listpocket_settings").BindFunc(invalidate)
}

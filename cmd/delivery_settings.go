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

func deliveryWhatsApp(pb *pocketbase.PocketBase) models.WhatsAppSettings {
	return deliverySettings(pb, models.ListPocketSettingsTypeWhatsApp, readWhatsAppSettings)
}

const appSettingsStoreKey = "delivery:app"

// cachedAppSettings returns the decoded app settings for read-mostly hot
// paths (e.g. the admin server config). The snapshot is shared, so callers
// must not mutate it. Errors are returned and never cached.
func cachedAppSettings(pb *pocketbase.PocketBase, load func() (models.Settings, error)) (models.Settings, error) {
	if pb == nil {
		return load()
	}
	entry := pb.Store().GetOrSet(appSettingsStoreKey, func() any { return &deliverySnapshot[models.Settings]{} }).(*deliverySnapshot[models.Settings])
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if time.Now().Before(entry.expires) {
		return entry.value, nil
	}
	value, err := load()
	if err != nil {
		return value, err
	}
	entry.value = value
	entry.expires = time.Now().Add(5 * time.Second)
	return value, nil
}

func bindDeliverySettings(pb *pocketbase.PocketBase) {
	invalidate := func(e *pbcore.RecordEvent) error {
		pb.Store().Remove("delivery:" + models.ListPocketSettingsTypeTextMessaging)
		pb.Store().Remove("delivery:" + models.ListPocketSettingsTypeWhatsApp)
		pb.Store().Remove(appSettingsStoreKey)
		return e.Next()
	}
	for _, col := range []string{"listpocket_settings", "listmonk_settings"} {
		pb.OnRecordAfterCreateSuccess(col).BindFunc(invalidate)
		pb.OnRecordAfterUpdateSuccess(col).BindFunc(invalidate)
		pb.OnRecordAfterDeleteSuccess(col).BindFunc(invalidate)
	}
}

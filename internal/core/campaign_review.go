package core

import (
	"context"

	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/models"
)

func (c *Core) ReviewDelivery(ctx context.Context, draft models.Campaign, lists []string, checkFields bool, scope campaignledger.FatigueScope) (campaignledger.DeliveryRisks, error) {
	return campaignledger.CheckDelivery(ctx, c.db, draft, lists, checkFields, scope)
}

// Resolve the same fallback template as the email sender.
func (c *Core) ReviewTemplate(id string) (string, error) {
	var body string
	err := c.db.Get(&body, `SELECT COALESCE((SELECT body FROM templates WHERE id=?),
 (SELECT body FROM templates WHERE is_default=1 AND type='campaign' LIMIT 1),'')`, id)
	return body, err
}

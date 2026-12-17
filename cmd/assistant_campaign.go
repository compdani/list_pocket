package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/models"
	pbmcp "github.com/compdani/pocketbase-mcp"
)

// Pin the template before approval so the reviewed choice survives a default change.
func (a *App) prepareCampaignProposal(_ context.Context, _ pbmcp.Principal, args map[string]any) (map[string]any, error) {
	draft := summaryObject(args, "draft")
	if draft == nil {
		return nil, pbmcp.Invalid("Provide a campaign draft.")
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		return nil, pbmcp.Invalid("Invalid campaign draft.")
	}
	raw, err = normalizeCampaignReqBody(raw)
	var target campReq
	if err != nil || json.Unmarshal(raw, &target) != nil {
		return nil, pbmcp.Invalid("Check the campaign fields. Use list_record_ids and include_tags as arrays of strings.")
	}
	if len(target.ListRecordIDs) == 0 && (len(target.ListIDs) > 0 || len(core.NormalizeCampaignTags(target.IncludeTags)) == 0 || target.Type == models.CampaignTypeOptin) {
		return nil, pbmcp.Invalid("Choose list_record_ids or include_tags for the audience. Campaign tags are labels only. Opt-in campaigns require lists.")
	}
	delete(draft, "template_name")
	messenger := summaryText(draft, "messenger")
	if messenger != "" && messenger != "email" && !strings.HasPrefix(messenger, "email-") {
		return args, nil
	}
	switch summaryText(draft, "content_type") {
	case "visual", "grapes_mjml":
		return nil, pbmcp.Invalid("Provide the message as richtext or HTML and set template_id separately for the design.")
	}
	templates, err := a.core.GetTemplates("", false)
	if err != nil {
		return nil, err
	}
	id := summaryText(draft, "template_id")
	var candidates, defaults []models.Template
	for _, t := range templates {
		if (t.Type != models.TemplateTypeCampaign && t.Type != models.TemplateTypeCampaignVisual && t.Type != models.TemplateTypeCampaignGrapes) || !models.HasContentSlot(t.Body) {
			continue
		}
		if id != "" && t.RecordID != id {
			continue
		}
		candidates = append(candidates, t)
		if t.IsDefault {
			defaults = append(defaults, t)
		}
	}
	if len(defaults) == 1 {
		candidates = defaults
	}
	switch len(candidates) {
	case 0:
		if id != "" {
			return nil, pbmcp.Invalid("Choose an email template with a content slot from templates.")
		}
	case 1:
		draft["template_id"] = candidates[0].RecordID
		draft["template_name"] = candidates[0].Name
	default:
		return nil, pbmcp.Invalid("Several email templates fit. Ask which template to use, then supply template_id.")
	}
	return args, nil
}

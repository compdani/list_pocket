package main

import (
	"ganigeorgiev.com/pocketbase/dbx"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/models"
)

// Sending is additive to campaign management. Scoped senders must be
// authorized for the whole audience, including campaigns spanning lists.
func (a *App) checkCampaignSend(user auth.User, id string) error {
	if !user.HasPerm(auth.PermCampaignsSend) || !(user.HasPerm(auth.PermCampaignsManage) || user.HasPerm(auth.PermCampaignsManageAll)) {
		return apperr.Forbidden(a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermCampaignsSend))
	}
	if user.HasPerm(auth.PermCampaignsManageAll) {
		return nil
	}
	const access = auth.PermTypeGet | auth.PermTypeManage
	if all, _ := user.GetPermittedLists(access); all {
		return nil
	}
	rows, err := a.pb.FindRecordsByFilter("campaign_lists", "campaign_id={:id}", "", 0, 0, dbx.Params{"id": id})
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.GetString("list_id"))
	}
	if len(ids) == 0 || len(user.FilterListsByPerm(access, ids)) != len(ids) {
		return apperr.Forbidden(a.i18n.Ts("globals.messages.permissionDenied", "name", auth.PermCampaignsManage))
	}
	return nil
}

// Both assistant and UI approvals must check the actual (possibly edited)
// campaign target. Rejecting an approval never requires send permission.
func (a *App) checkSendApproval(re *pbcore.RequestEvent, id string, approved bool, edited any) error {
	if !approved {
		return nil
	}
	row, err := a.pb.FindRecordById("flow_approvals", id)
	if err != nil {
		return apperr.BadRequest("approval not found")
	}
	if row.GetString("kind") != "tool" {
		return nil
	}
	var payload map[string]any
	if err := row.UnmarshalJSONField("payload", &payload); err != nil {
		return apperr.BadRequest("invalid approval payload")
	}
	if payload["tool"] != "campaigns.start" {
		return nil
	}
	if edited != nil {
		payload, _ = edited.(map[string]any)
	}
	input, _ := payload["input"].(map[string]any)
	return a.checkCampaignSend(auth.GetUserRE(re), argStr(input, "campaign"))
}

// Workflow execution may be delayed. Reload the approver's current grants.
func (a *App) checkWorkflowSender(executionID, campaignID string) error {
	row, err := a.pb.FindFirstRecordByFilter("flow_approvals", "node_run={:id} && status='approved' && kind='tool'", dbx.Params{"id": executionID})
	if err != nil || executionID == "" || campaignID == "" || row.GetString("decided_by") == "" {
		return auth.ErrPermDenied
	}
	var payload, edited map[string]any
	if row.UnmarshalJSONField("payload", &payload) != nil || payload["tool"] != "campaigns.start" {
		return auth.ErrPermDenied
	}
	if row.GetString("edited_payload") != "" {
		if row.UnmarshalJSONField("edited_payload", &edited) != nil {
			return auth.ErrPermDenied
		}
		if edited != nil {
			payload = edited
		}
	}
	input, _ := payload["input"].(map[string]any)
	if argStr(input, "campaign") != campaignID {
		return auth.ErrPermDenied
	}
	user, err := a.core.GetUser(row.GetString("decided_by"), "", "")
	if err != nil || user.Status != auth.UserStatusEnabled {
		return auth.ErrPermDenied
	}
	return a.checkCampaignSend(user, campaignID)
}

func startsDelivery(status string) bool {
	return status == models.CampaignStatusRunning || status == models.CampaignStatusScheduled
}

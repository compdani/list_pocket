package main

import (
	"github.com/compdani/list_pocket/internal/flow/chatgpt"
	"net/http"
	"path"
	"regexp"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
)

const (
	// stdInputMaxLen is the maximum allowed length for a standard input field.
	stdInputMaxLen = 2000

	// URIs.
	uriAdmin = "/admin"
)

type okResp struct {
	Data any `json:"data"`
}

var (
	reUUID = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
)

// registerHandlers registers HTTP handlers on the PocketBase router.
func registerHandlers(se *router.Router[*pbcore.RequestEvent], a *App) {

	//Token exchange routes
	auth.RegisterExchangeRoutes(se)

	admin := se.Group("")
	admin.GET(path.Join(uriAdmin, "/setup"), asHandler(a.LoginSetupPage))
	admin.POST(path.Join(uriAdmin, "/setup"), asHandler(a.LoginSetupPage))
	admin.GET(path.Join(uriAdmin, "/custom.css"), asHandler(serveCustomAppearance("admin.custom_css")))
	admin.GET(path.Join(uriAdmin, "/custom.js"), asHandler(serveCustomAppearance("admin.custom_js")))
	admin.GET("/custom.css", asHandler(serveCustomAppearance("admin.custom_css")))
	admin.GET("/custom.js", asHandler(serveCustomAppearance("admin.custom_js")))

	// Admin SPA routing: static assets are served separately via apis.Static in init.go.
	// All other GET requests under /admin fall back to the Vue SPA index unless
	// initial setup is still required, in which case they redirect to /admin/setup.
	se.GET(path.Join(uriAdmin, ""), serveAdminSPAFallback(a))
	se.GET(path.Join(uriAdmin, "/{path...}"), serveAdminSPAFallback(a))

	authAPI := se.Group("/mailapi/auth").BindFunc(a.limitRequests(&a.authLimit))
	authAPI.POST("/login", asHandler(a.AuthLogin))
	authAPI.POST("/twofa", asHandler(a.AuthVerifyTwoFA))
	authAPI.POST("/forgot", asHandler(a.AuthForgotPassword))
	authAPI.POST("/reset", asHandler(a.AuthResetPassword))
	authAPI.POST("/confirm-email", asHandler(a.ConfirmProfileEmail))

	pmRE := a.auth.PermRE
	// Compression skips the SSE endpoints (see skipCompression).
	api := se.Group("/mailapi").Bind(apis.RequireAuth("users")).BindFunc(hydrateAuthUser).Bind(compressMiddleware())

	api.GET("/health", asHandler(a.HealthCheck))
	api.GET("/config", asHandler(a.GetServerConfig))
	api.GET("/dashboard/widgets", asHandler(a.GetDashboardWidgets))
	api.GET("/dashboard/charts", asHandler(a.GetDashboardCharts))
	api.GET("/dashboard/counts", asHandler(a.GetDashboardCounts))

	api.GET("/plugins/ui", asHandler(a.GetPluginsUI))
	api.GET("/plugins", asHandler(requireSuperAdmin(a.ListPlugins)))
	api.POST("/plugins", asHandler(requireSuperAdmin(a.InstallPlugin))).Bind(apis.BodyLimit(maxPluginUploadBytes))
	api.POST("/plugins/{id}/enable", asHandler(requireSuperAdmin(a.EnablePlugin)))
	api.POST("/plugins/{id}/disable", asHandler(requireSuperAdmin(a.DisablePlugin)))
	api.DELETE("/plugins/{id}", asHandler(requireSuperAdmin(a.UninstallPlugin)))
	api.GET("/plugins/{id}/settings", asHandler(requireSuperAdmin(a.GetPluginSettings)))
	api.PUT("/plugins/{id}/settings", asHandler(requireSuperAdmin(a.UpdatePluginSettings)))
	// One registration per method: the router rejects a method-less pattern here
	// because it overlaps with "GET /".
	for _, method := range pluginRouteMethods {
		api.Route(method, "/plugins/{id}/api/{path...}", asHandler(a.PluginAdminRoute))
	}

	api.GET("/settings", asHandler(pmRE(a.GetSettings, "settings:get")))
	api.PUT("/settings", asHandler(pmRE(a.UpdateSettings, "settings:manage")))
	api.GET("/settings/ai-builder", asHandler(pmRE(a.GetAIBuilderSettings, "settings:get")))
	api.PUT("/settings/ai-builder", asHandler(pmRE(a.UpdateAIBuilderSettings, "settings:manage")))
	api.PUT("/settings/{key}", asHandler(pmRE(a.UpdateSettingsByKey, "settings:manage")))
	api.POST("/settings/smtp/test", asHandler(pmRE(a.TestSMTPSettings, "settings:manage"))).Bind(apis.BodyLimit(1 << 20))
	api.GET("/settings/whatsapp", asHandler(pmRE(a.GetWhatsAppSettings, "settings:get")))
	api.PUT("/settings/whatsapp", asHandler(pmRE(a.UpdateWhatsAppSettings, "settings:manage")))
	api.POST("/settings/whatsapp/test", asHandler(pmRE(a.TestWhatsAppSettings, "settings:manage")))
	api.POST("/settings/whatsapp/consent-copy", asHandler(pmRE(a.CopyWhatsAppConsent, "settings:manage")))
	api.GET("/whatsapp/templates", asHandler(pmRE(a.GetWhatsAppTemplates, "campaigns:get_all", "campaigns:get")))
	api.GET("/campaigns/{id}/whatsapp-stats", asHandler(pmRE(a.GetWhatsAppCampaignStats, "campaigns:get_all", "campaigns:get")))
	api.GET("/subscribers/{id}/whatsapp", asHandler(pmRE(a.GetWhatsAppThread, "subscribers:get_all", "subscribers:get")))
	api.POST("/subscribers/{id}/whatsapp/reply", asHandler(pmRE(a.SendWhatsAppReply, "whatsapp:reply")))
	api.GET("/whatsapp/channels", asHandler(pmRE(a.GetWhatsAppChannels, "whatsapp:post")))
	api.GET("/whatsapp/channel-posts", asHandler(pmRE(a.GetWhatsAppChannelPosts, "whatsapp:post")))
	api.POST("/whatsapp/channel-posts", asHandler(pmRE(a.CreateWhatsAppChannelPost, "whatsapp:post")))
	api.PUT("/whatsapp/channel-posts/{id}", asHandler(pmRE(a.UpdateWhatsAppChannelPost, "whatsapp:post")))
	api.DELETE("/whatsapp/channel-posts/{id}", asHandler(pmRE(a.DeleteWhatsAppChannelPost, "whatsapp:post")))
	api.POST("/whatsapp/channel-posts/{id}/retry", asHandler(pmRE(a.RetryWhatsAppChannelPost, "whatsapp:post")))
	api.GET("/settings/text-messaging", asHandler(pmRE(a.GetTextMessagingSettings, "settings:get")))
	api.PUT("/settings/text-messaging", asHandler(pmRE(a.UpdateTextMessagingSettings, "settings:manage")))
	api.POST("/settings/text-messaging/test", asHandler(pmRE(a.TestTextMessagingSettings, "settings:manage")))
	api.POST("/webhooks/email-replies", asHandler(pmRE(a.InboundEmailReplyWebhook, "webhooks:post_bounce")))
	api.POST("/admin/reload", asHandler(pmRE(a.ReloadApp, "settings:manage")))
	api.GET("/logs", asHandler(pmRE(a.GetLogs, "settings:get")))
	api.GET("/about", asHandler(a.GetAboutInfo))

	api.GET("/subscribers", asHandler(pmRE(a.QuerySubscribers, "subscribers:get_all", "subscribers:get")))
	api.GET("/subscribers/{id}", asHandler(pmRE(a.GetSubscriber, "subscribers:get_all", "subscribers:get")))
	api.GET("/subscribers/{id}/channels", asHandler(pmRE(a.GetSubscriberChannels, "subscribers:get_all", "subscribers:get")))
	api.POST("/subscribers/{id}/channels/address", asHandler(pmRE(a.AddSubscriberChannelAddress, "subscribers:manage")))
	api.DELETE("/subscribers/{id}/channels/address", asHandler(pmRE(a.RemoveSubscriberChannelAddress, "subscribers:manage")))
	api.PUT("/subscribers/{id}/channels/consent", asHandler(pmRE(a.SetSubscriberChannelConsent, "subscribers:manage")))
	api.GET("/subscribers/{id}/activity", asHandler(pmRE(a.GetSubscriberActivity, "subscribers:get_all", "subscribers:get")))
	api.GET("/subscribers/{id}/timeline", asHandler(pmRE(a.GetSubscriberTimeline, "subscribers:get_all", "subscribers:get")))
	api.GET("/subscribers/{id}/export", asHandler(pmRE(a.ExportSubscriberData, "subscribers:get_all", "subscribers:get")))
	api.GET("/inbound-email-replies/{replyId}/attachments", asHandler(pmRE(a.GetInboundEmailAttachments, "subscribers:get_all", "subscribers:get")))
	api.GET("/inbound-email-attachments/{id}/download", asHandler(pmRE(a.DownloadInboundEmailAttachment, "subscribers:get_all", "subscribers:get")))
	api.GET("/subscribers/{id}/profile", asHandler(pmRE(a.GetContactProfile, "subscribers:get_all", "subscribers:get")))
	api.PUT("/subscribers/{id}/profile", asHandler(pmRE(a.UpdateContactProfile, "subscribers:manage")))
	api.GET("/subscribers/{id}/notes", asHandler(pmRE(a.GetContactNotes, "subscribers:get_all", "subscribers:get")))
	api.POST("/subscribers/{id}/notes", asHandler(pmRE(a.CreateContactNote, "subscribers:manage")))
	api.PUT("/subscribers/{id}/notes/{noteId}", asHandler(pmRE(a.UpdateContactNote, "subscribers:manage")))
	api.DELETE("/subscribers/{id}/notes/{noteId}", asHandler(pmRE(a.DeleteContactNote, "subscribers:manage")))
	api.GET("/subscribers/{id}/tasks", asHandler(pmRE(a.GetContactTasks, "subscribers:get_all", "subscribers:get")))
	api.POST("/subscribers/{id}/tasks", asHandler(pmRE(a.CreateContactTask, "subscribers:manage")))
	api.PUT("/subscribers/{id}/tasks/{taskId}", asHandler(pmRE(a.UpdateContactTask, "subscribers:manage")))
	api.DELETE("/subscribers/{id}/tasks/{taskId}", asHandler(pmRE(a.DeleteContactTask, "subscribers:manage")))
	api.GET("/crm/assignees", asHandler(pmRE(a.GetCRMAssignees, "subscribers:get_all", "subscribers:get")))
	api.GET("/crm/tasks", asHandler(pmRE(a.GetAllContactTasks, "subscribers:get_all")))
	api.GET("/boards", asHandler(pmRE(a.GetBoards, "boards:get")))
	api.POST("/boards", asHandler(pmRE(a.CreateBoard, "boards:manage")))
	api.GET("/boards/{board}", asHandler(pmRE(a.GetBoard, "boards:get")))
	api.PUT("/boards/{board}", asHandler(pmRE(a.UpdateBoard, "boards:manage")))
	api.DELETE("/boards/{board}", asHandler(pmRE(a.DeleteBoard, "boards:manage")))
	api.POST("/boards/{board}/stages", asHandler(pmRE(a.CreateBoardStage, "boards:manage")))
	api.PUT("/boards/{board}/stages/order", asHandler(pmRE(a.ReorderBoardStages, "boards:manage")))
	api.PUT("/boards/{board}/stages/{stage}", asHandler(pmRE(a.UpdateBoardStage, "boards:manage")))
	api.DELETE("/boards/{board}/stages/{stage}", asHandler(pmRE(a.DeleteBoardStage, "boards:manage")))
	api.POST("/boards/{board}/cards", asHandler(pmRE(a.AddBoardCards, "boards:manage")))
	api.PUT("/boards/{board}/cards/{id}", asHandler(pmRE(a.MoveBoardCard, "boards:manage")))
	api.DELETE("/boards/{board}/cards/{id}", asHandler(pmRE(a.RemoveBoardCard, "boards:manage")))
	api.GET("/subscribers/{id}/boards", asHandler(pmRE(a.GetContactBoards, "boards:get")))
	api.GET("/conversations", asHandler(pmRE(a.GetConversations, "inbox:get")))
	api.GET("/conversations/thread", asHandler(pmRE(a.GetConversationThread, "inbox:get")))
	api.POST("/conversations/read", asHandler(pmRE(a.MarkConversationRead, "inbox:get")))
	api.PUT("/conversations/closed", asHandler(pmRE(a.SetConversationClosed, "inbox:manage")))
	api.POST("/conversations/reply", asHandler(pmRE(a.SendConversationReply, "inbox:manage")))
	api.GET("/nav-counts", asHandler(a.GetNavCounts))
	api.GET("/ai/settings", asHandler(pmRE(a.GetAISettings, "settings:get")))
	api.PUT("/ai/settings/default", asHandler(pmRE(a.SetAIDefault, "settings:manage")))
	api.POST("/ai/chatgpt/login", asHandler(pmRE(a.ChatGPTLogin, "settings:manage")))
	api.POST("/ai/chatgpt/cancel", asHandler(pmRE(a.ChatGPTCancel, "settings:manage")))
	api.POST("/ai/chatgpt/callback", asHandler(pmRE(a.ChatGPTCallback, "settings:manage")))
	api.POST("/ai/chatgpt/import", asHandler(pmRE(a.ChatGPTImport, "settings:manage")))
	api.POST("/ai/chatgpt/logout", asHandler(pmRE(a.ChatGPTLogout, "settings:manage")))
	api.GET("/agent/models", asHandler(a.GetAgentModels))
	api.GET("/agent/mentions", asHandler(a.GetAgentMentions))
	api.POST("/agent/preview", asHandler(a.PreviewAgentContext))
	api.POST("/agent/preview-proposal", asHandler(pmRE(a.PreviewAgentProposal, permFlowsGet, permFlowsManage)))
	api.GET("/flows", asHandler(pmRE(a.GetFlows, permFlowsGet, permFlowsManage)))
	api.POST("/flows", asHandler(pmRE(a.CreateFlow, permFlowsManage)))
	api.GET("/flows/catalog", asHandler(pmRE(a.GetFlowCatalog, permFlowsGet, permFlowsManage)))
	api.GET("/flows/deliveries/{id}", asHandler(pmRE(a.getFlowDelivery, permFlowsGet, permFlowsManage)))
	api.GET("/flows/{id}", asHandler(pmRE(a.GetFlow, permFlowsGet, permFlowsManage)))
	api.PUT("/flows/{id}/draft", asHandler(pmRE(a.SaveFlowDraft, permFlowsManage)))
	api.POST("/flows/validate", asHandler(pmRE(a.ValidateFlow, permFlowsGet, permFlowsManage)))
	api.POST("/flows/email-preview", asHandler(pmRE(a.PreviewFlowEmail, permFlowsGet, permFlowsManage, "inbox:manage")))
	api.POST("/flows/{id}/publish", asHandler(pmRE(a.PublishFlow, permFlowsManage)))
	api.PUT("/flows/{id}/enabled", asHandler(pmRE(a.SetFlowEnabled, permFlowsManage)))
	api.POST("/flows/{id}/duplicate", asHandler(pmRE(a.DuplicateFlow, permFlowsManage)))
	api.DELETE("/flows/{id}", asHandler(pmRE(a.DeleteFlow, permFlowsManage)))
	api.POST("/flows/{id}/run", asHandler(pmRE(a.RunFlow, permFlowsRun, permFlowsManage)))
	api.POST("/flows/{id}/enroll", asHandler(pmRE(a.EnrollFlowSubscribers, permFlowsRun, permFlowsManage)))
	api.POST("/flows/{id}/test", asHandler(pmRE(a.TestFlow, permFlowsManage)))
	api.GET("/flow-runs", asHandler(pmRE(a.GetFlowRuns, permFlowsGet, permFlowsManage)))
	api.GET("/flow-runs/{id}", asHandler(pmRE(a.GetFlowRun, permFlowsGet, permFlowsManage)))
	api.POST("/flow-runs/{id}/cancel", asHandler(pmRE(a.CancelFlowRun, permFlowsRun, permFlowsManage)))
	api.GET("/flow-approvals", asHandler(pmRE(a.GetFlowApprovals, permFlowsApprove, permFlowsGet, permFlowsManage)))
	api.POST("/flow-approvals/{id}/decide", asHandler(pmRE(a.DecideFlowApproval, permFlowsApprove)))
	api.GET("/inbound-emails", asHandler(pmRE(a.GetInboundEmailInbox, "inbox:get")))
	api.GET("/inbound-emails/{id}", asHandler(pmRE(a.GetInboundEmailByID, "inbox:get")))
	api.PUT("/inbound-emails/{id}/spam", asHandler(pmRE(a.UpdateInboundEmailSpamStatus, "inbox:manage")))
	api.GET("/inbound-email-spam-rules", asHandler(pmRE(a.GetInboundSpamRules, "inbox:manage")))
	api.DELETE("/inbound-email-spam-rules/{id}", asHandler(pmRE(a.DeleteInboundSpamRule, "inbox:manage")))
	api.DELETE("/maintenance/inbound-emails/spam", asHandler(pmRE(a.GCSpamInboundEmails, "inbox:manage")))
	api.GET("/subscribers/{id}/bounces", asHandler(pmRE(a.GetSubscriberBounces, "bounces:get")))
	api.DELETE("/subscribers/{id}/activity/{kind}", asHandler(pmRE(a.ClearSubscriberActivity, "subscribers:manage")))
	api.POST("/subscribers/query/activity/{kind}", asHandler(pmRE(a.ClearSubscriberActivity, "subscribers:manage")))
	api.DELETE("/subscribers/{id}/bounces", asHandler(pmRE(a.DeleteSubscriberBounces, "bounces:manage")))
	api.POST("/subscribers", asHandler(pmRE(a.CreateSubscriber, "subscribers:manage")))
	api.PUT("/subscribers/{id}", asHandler(pmRE(a.UpdateSubscriber, "subscribers:manage")))
	api.PATCH("/subscribers/{id}", asHandler(pmRE(a.PatchSubscriber, "subscribers:manage")))
	api.POST("/subscribers/{id}/optin", asHandler(pmRE(a.SubscriberSendOptin, "subscribers:manage")))
	api.POST("/subscribers/{id}/sms-opt-out", asHandler(pmRE(a.SubscriberSMSOptOut, "subscribers:manage")))
	api.PUT("/subscribers/blocklist", asHandler(pmRE(a.BlocklistSubscribers, "subscribers:manage")))
	api.PUT("/subscribers/{first}/{second}", asHandler(func(re *pbcore.RequestEvent) error {
		switch {
		case pathParam(re, "first") == "lists":
			re.Set("override_id", pathParam(re, "second"))
			return pmRE(a.ManageSubscriberLists, "subscribers:manage")(re)
		case pathParam(re, "second") == "blocklist":
			re.Set("override_id", pathParam(re, "first"))
			return pmRE(a.BlocklistSubscriber, "subscribers:manage")(re)
		default:
			return apperr.NotFound("404 unknown endpoint")
		}
	}))
	api.PUT("/subscribers/lists", asHandler(pmRE(a.ManageSubscriberLists, "subscribers:manage")))
	api.PUT("/subscribers/bulk-update", asHandler(pmRE(a.BulkUpdateSubscribers, "subscribers:manage")))
	api.POST("/subscribers/bulk-add", asHandler(pmRE(a.BulkAddSubscribers, "subscribers:import")))
	api.DELETE("/subscribers/{id}", asHandler(pmRE(a.DeleteSubscriber, "subscribers:manage")))
	api.DELETE("/subscribers", asHandler(pmRE(a.DeleteSubscribers, "subscribers:manage")))

	api.GET("/bounces", asHandler(pmRE(a.GetBounces, "bounces:get")))
	api.PUT("/bounces/blocklist", asHandler(pmRE(a.BlocklistBouncedSubscribers, "bounces:manage")))
	api.GET("/bounces/{id}", asHandler(pmRE(a.GetBounce, "bounces:get")))
	api.DELETE("/bounces", asHandler(pmRE(a.DeleteBounces, "bounces:manage")))
	api.DELETE("/bounces/{id}", asHandler(pmRE(a.DeleteBounce, "bounces:manage")))

	api.POST("/subscribers/query/delete", asHandler(pmRE(a.DeleteSubscribersByQuery, "subscribers:manage")))
	api.PUT("/subscribers/query/blocklist", asHandler(pmRE(a.BlocklistSubscribersByQuery, "subscribers:manage")))
	api.PUT("/subscribers/query/lists", asHandler(pmRE(a.ManageSubscriberListsByQuery, "subscribers:manage")))
	api.GET("/subscribers/export", asHandler(pmRE(a.ExportSubscribers, "subscribers:get_all", "subscribers:get")))

	api.GET("/import/subscribers", asHandler(pmRE(a.GetImportSubscribers, "subscribers:import")))
	api.GET("/import/subscribers/logs", asHandler(pmRE(a.GetImportSubscriberStats, "subscribers:import")))
	api.POST("/import/subscribers", asHandler(pmRE(a.ImportSubscribers, "subscribers:import")))
	api.DELETE("/import/subscribers", asHandler(pmRE(a.StopImportSubscribers, "subscribers:import")))

	api.GET("/lists", asHandler(a.GetLists))
	api.GET("/lists/{id}", asHandler(a.GetList))
	api.GET("/lists/{id}/analytics", asHandler(a.GetListAnalytics))
	api.POST("/lists", asHandler(pmRE(a.CreateList, "lists:manage_all")))
	api.PUT("/lists/{id}", asHandler(a.UpdateList))
	api.DELETE("/lists", asHandler(a.DeleteLists))
	api.DELETE("/lists/{id}", asHandler(a.DeleteList))

	api.GET("/campaign-inbox", asHandler(pmRE(a.CampaignInbox, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/campaign-inbox", asHandler(pmRE(a.CampaignInbox, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaign-reviews/{id}", asHandler(pmRE(a.CampaignReview, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaign-reviews/{id}", asHandler(pmRE(a.CampaignReview, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaign-library", asHandler(pmRE(a.CampaignLibrary, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaign-library/{id}", asHandler(pmRE(a.CampaignOrganization, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/campaign-library/{id}", asHandler(pmRE(a.CampaignOrganization, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaign-presets", asHandler(pmRE(a.CampaignPresets, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaign-presets/{id}", asHandler(pmRE(a.CampaignPresets, "campaigns:manage_all", "campaigns:manage")))
	api.DELETE("/campaign-presets/{id}", asHandler(pmRE(a.CampaignPresets, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaign-calendar", asHandler(pmRE(a.CampaignCalendar, "campaigns:get_all", "campaigns:get")))
	api.PUT("/campaign-calendar/{id}", asHandler(pmRE(a.MoveCampaign, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaigns", asHandler(pmRE(a.GetCampaigns, "campaigns:get_all", "campaigns:get")))
	api.GET("/campaigns/running/stats", asHandler(pmRE(a.GetRunningCampaignStats, "campaigns:get_all", "campaigns:get")))
	api.GET("/audience-segments", asHandler(pmRE(a.AudienceSegments, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/audience-segments", asHandler(pmRE(a.AudienceSegments, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/audience-segments/{id}", asHandler(pmRE(a.AudienceSegments, "campaigns:manage_all", "campaigns:manage")))
	api.DELETE("/audience-segments/{id}", asHandler(pmRE(a.AudienceSegments, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaigns/draft-preview", asHandler(pmRE(a.PreviewCampaignDraft, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaigns/audience", asHandler(pmRE(a.EstimateCampaignAudience, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaigns/{id}/conversions", asHandler(pmRE(a.CampaignConversions, "campaigns:get_analytics")))
	api.POST("/campaigns/{id}/conversions", asHandler(pmRE(a.CampaignConversions, "campaigns:get_analytics")))
	api.GET("/campaigns/{id}/insights", asHandler(pmRE(a.CampaignInsights, "campaigns:get_analytics")))
	api.GET("/campaigns/{id}/follow-ups", asHandler(pmRE(a.CampaignFollowUps, "campaigns:get_analytics")))
	api.GET("/campaigns/{id}/recover", asHandler(pmRE(a.GetCampaignRecover, "campaigns:manage_all", "campaigns:manage")))
	api.GET("/campaigns/{id}", asHandler(pmRE(a.GetCampaign, "campaigns:get_all", "campaigns:get")))
	api.GET("/campaigns/{first}/{second}", asHandler(func(re *pbcore.RequestEvent) error {
		switch {
		case pathParam(re, "first") == "analytics":
			re.Set("override_type", pathParam(re, "second"))
			return pmRE(a.GetCampaignViewAnalytics, "campaigns:get_analytics")(re)
		case pathParam(re, "second") == "preview":
			re.Set("override_id", pathParam(re, "first"))
			return pmRE(a.PreviewCampaign, "campaigns:get_all", "campaigns:get")(re)
		default:
			return apperr.NotFound("404 unknown endpoint")
		}
	}))
	api.POST("/campaigns/{id}/preview/archive", asHandler(pmRE(a.PreviewCampaignArchive, "campaigns:get_all", "campaigns:get")))
	api.POST("/campaigns/{id}/preview", asHandler(pmRE(a.PreviewCampaign, "campaigns:get_all", "campaigns:get")))
	api.POST("/campaigns/{id}/content", asHandler(pmRE(a.CampaignContent, "campaigns:manage_all", "campaigns:manage", permFlowsManage, "inbox:manage")))
	api.POST("/campaigns/{id}/text", asHandler(pmRE(a.PreviewCampaign, "campaigns:get")))
	api.POST("/campaigns/{id}/test", asHandler(pmRE(a.TestCampaign, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaigns", asHandler(pmRE(a.CreateCampaign, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/campaigns/{id}", asHandler(pmRE(a.UpdateCampaign, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/campaigns/{id}/status", asHandler(pmRE(a.UpdateCampaignStatus, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaigns/{id}/recover", asHandler(pmRE(a.RecoverCampaign, "campaigns:manage_all", "campaigns:manage")))
	api.POST("/campaigns/{id}/ledger/resolve-inflight", asHandler(pmRE(a.ResolveCampaignLedgerInflight, "campaigns:manage_all", "campaigns:manage")))
	api.PUT("/campaigns/{id}/archive", asHandler(pmRE(a.UpdateCampaignArchive, "campaigns:manage_all", "campaigns:manage")))
	api.DELETE("/campaigns", asHandler(pmRE(a.DeleteCampaigns, "campaigns:manage", "campaigns:manage_all")))
	api.DELETE("/campaigns/{id}", asHandler(pmRE(a.DeleteCampaign, "campaigns:manage_all", "campaigns:manage")))

	api.GET("/pictures", asHandler(pmRE(a.listPictures, "media:get")))
	api.POST("/pictures", asHandler(pmRE(a.uploadPicture, "media:manage")))
	api.PUT("/pictures/{id}/tags", asHandler(pmRE(a.updatePictureTags, "media:manage")))
	api.DELETE("/pictures/{id}", asHandler(pmRE(a.deletePicture, "media:manage")))
	api.GET("/subscriber-tags", asHandler(pmRE(a.tagCatalog("subscriber_tags", false), "subscribers:get", "subscribers:get_all")))
	api.POST("/subscriber-tags", asHandler(pmRE(a.tagCatalog("subscriber_tags", true), "subscribers:manage", "subscribers:manage_all")))
	api.GET("/campaign-tags", asHandler(pmRE(a.tagCatalog("campaign_tags", false), "campaigns:get", "campaigns:get_all")))
	api.POST("/campaign-tags", asHandler(pmRE(a.tagCatalog("campaign_tags", true), "campaigns:manage", "campaigns:manage_all")))
	api.GET("/media", asHandler(pmRE(a.GetAllMedia, "media:get")))
	api.GET("/media/{id}", asHandler(pmRE(a.GetMedia, "media:get")))
	api.POST("/media", asHandler(pmRE(a.UploadMedia, "media:manage")))
	api.DELETE("/media/{id}", asHandler(pmRE(a.DeleteMedia, "media:manage")))

	api.GET("/templates", asHandler(pmRE(a.GetTemplates, "templates:get")))
	api.GET("/templates/{id}", asHandler(pmRE(a.GetTemplate, "templates:get")))
	api.GET("/templates/{id}/preview", asHandler(pmRE(a.PreviewTemplate, "templates:get")))
	api.POST("/templates/preview", asHandler(pmRE(a.PreviewTemplateBody, "templates:get")))
	api.POST("/templates", asHandler(pmRE(a.CreateTemplate, "templates:manage")))
	api.PUT("/templates/{id}", asHandler(pmRE(a.UpdateTemplate, "templates:manage")))
	api.PUT("/templates/{id}/default", asHandler(pmRE(a.TemplateSetDefault, "templates:manage")))
	api.DELETE("/templates/{id}", asHandler(pmRE(a.DeleteTemplate, "templates:manage")))

	api.POST("/ai/campaign-builder/jobs", asHandler(pmRE(a.CreateAICampaignBuilderJob, "campaigns:manage_all", "campaigns:manage", "templates:manage")))
	api.GET("/ai/campaign-builder/jobs/{id}", asHandler(pmRE(a.GetAICampaignBuilderJob, "campaigns:manage_all", "campaigns:manage", "templates:manage")))
	api.GET("/ai/campaign-builder/jobs/{id}/stream", asHandler(pmRE(a.StreamAICampaignBuilderJob, "campaigns:manage_all", "campaigns:manage", "templates:manage")))
	api.POST("/ai/campaign-builder/jobs/{id}/cancel", asHandler(pmRE(a.CancelAICampaignBuilderJob, "campaigns:manage_all", "campaigns:manage", "templates:manage")))

	api.DELETE("/maintenance/subscribers/{type}", asHandler(pmRE(a.GCSubscribers, "settings:maintain")))
	api.DELETE("/maintenance/analytics/{type}", asHandler(pmRE(a.GCCampaignAnalytics, "settings:maintain")))
	api.DELETE("/maintenance/subscriptions/unconfirmed", asHandler(pmRE(a.GCSubscriptions, "settings:maintain")))

	api.GET("/tx", asHandler(pmRE(a.GetTxMessages, "tx:get")))
	api.GET("/tx/{id}", asHandler(pmRE(a.GetTxMessage, "tx:get")))
	api.POST("/tx", asHandler(pmRE(a.SendTxMessage, "tx:send")))

	api.GET("/profile", asHandler(a.GetUserProfile))
	api.PUT("/profile", asHandler(a.UpdateUserProfile)).BindFunc(a.limitRequests(&a.profileLimit))
	api.GET("/users", asHandler(pmRE(a.GetUsers, "users:get")))
	api.GET("/users/{id}", asHandler(pmRE(a.GetUser, "users:get")))
	api.POST("/users", asHandler(pmRE(a.CreateUser, "users:manage")))
	api.PUT("/users/{id}", asHandler(pmRE(a.UpdateUser, "users:manage")))
	api.DELETE("/users", asHandler(pmRE(a.DeleteUsers, "users:manage")))
	api.DELETE("/users/{id}", asHandler(pmRE(a.DeleteUser, "users:manage")))
	api.POST("/logout", asHandler(a.Logout))

	api.GET("/users/{id}/twofa/totp", asHandler(a.GenerateTOTPQR))
	api.PUT("/users/{id}/twofa", asHandler(a.EnableTOTP)).BindFunc(a.limitRequests(&a.profileLimit))
	api.DELETE("/users/{id}/twofa", asHandler(a.DisableTOTP)).BindFunc(a.limitRequests(&a.profileLimit))

	api.GET("/roles/users", asHandler(pmRE(a.GetUserRoles, "roles:get")))
	api.GET("/roles/lists", asHandler(pmRE(a.GeListRoles, "roles:get")))
	api.POST("/roles/users", asHandler(pmRE(a.CreateUserRole, "roles:manage")))
	api.POST("/roles/lists", asHandler(pmRE(a.CreateListRole, "roles:manage")))
	api.PUT("/roles/users/{id}", asHandler(pmRE(a.UpdateUserRole, "roles:manage")))
	api.PUT("/roles/lists/{id}", asHandler(pmRE(a.UpdateListRole, "roles:manage")))
	api.DELETE("/roles/{id}", asHandler(pmRE(a.DeleteRole, "roles:manage")))

	if a.cfg.BounceWebhooksEnabled {
		api.POST("/webhooks/bounce", asHandler(pmRE(a.BounceWebhook, "webhooks:post_bounce"))).Bind(apis.BodyLimit(maxWebhookBodyBytes))
	}

	public := se.Group("")
	public.GET("/mailapi/events", asHandler(a.auth.APIMiddlewareRE(pmRE(a.EventStream, "settings:get"))))
	if a.cfg.BounceWebhooksEnabled {
		public.POST("/webhooks/service/{service}", asHandler(a.BounceWebhook)).Bind(apis.BodyLimit(maxWebhookBodyBytes))
	}
	public.POST("/webhooks/quo/{token}", asHandler(a.QuoMessageWebhook))
	public.POST("/webhooks/email-replies", asHandler(a.InboundEmailReplyWebhookPublic))
	public.GET("/webhooks/whatsapp", asHandler(a.WhatsAppWebhookVerify))
	public.POST("/webhooks/whatsapp", asHandler(a.WhatsAppWebhook))
	public.POST("/webhooks/flows/{id}/{token}", asHandler(a.FlowWebhook))
	public.GET(chatgpt.CallbackPath, asHandler(a.ChatGPTCallbackPage))
	public.POST("/webhooks/whatsapp/whapi/{token}", asHandler(a.WhatsAppWhapiWebhook))
	for _, method := range pluginRouteMethods {
		public.Route(method, "/webhooks/plugins/{plugin}/{path...}", asHandler(a.PluginWebhook))
	}

	// Home page. "GET /" is a catch-all and renders the home page for unknown
	// paths. The chat module registers its prefix per HTTP method, so this
	// catch-all no longer conflicts with it (the chat fixture test mounts
	// both and fails if serve panics).
	public.GET("/", asHandler(func(re *pbcore.RequestEvent) error {
		return renderTpl(re, http.StatusOK, "home", publicTpl{Title: "listpocket"})
	}))

	public.GET("/mailapi/lang/{lang}", asHandler(a.GetI18nLang)).Bind(compressMiddleware())
	public.GET("/mailapi/public/lists", asHandler(a.GetPublicLists))
	public.POST("/mailapi/public/subscription", asHandler(a.PublicSubscription)).BindFunc(a.limitRequests(&a.publicSubLimit))
	public.GET("/mailapi/public/captcha/altcha", asHandler(a.AltchaChallenge))
	if a.cfg.EnablePublicArchive {
		public.GET("/mailapi/public/archive", asHandler(a.GetCampaignArchives)).Bind(compressMiddleware())
	}

	public.GET("/subscription/form", asHandler(a.SubscriptionFormPage))
	public.POST("/subscription/form", asHandler(a.SubscriptionForm)).BindFunc(a.limitRequests(&a.publicSubLimit))
	public.GET("/subscription/{campUUID}/{subUUID}", asHandler(noIndexRE(a.hasUUIDRE(a.hasSubRE(a.SubscriptionPage), "campUUID", "subUUID")))).BindFunc(a.subscriberLink(true))
	public.POST("/subscription/{campUUID}/{subUUID}", asHandler(a.hasUUIDRE(a.hasSubRE(a.SubscriptionPrefs), "campUUID", "subUUID"))).BindFunc(a.subscriberLink(true))
	public.GET("/subscription/optin/{subUUID}", asHandler(noIndexRE(a.hasUUIDRE(a.hasSubRE(a.OptinPage), "subUUID")))).BindFunc(a.subscriberLink(true))
	public.POST("/subscription/optin/{subUUID}", asHandler(a.hasUUIDRE(a.hasSubRE(a.OptinPage), "subUUID"))).BindFunc(a.subscriberLink(true))
	public.POST("/subscription/export/{subID}", asHandler(a.hasRecordIDRE(a.hasSubRE(a.privacyAction("export", a.SelfExportSubscriberData)), "subID"))).BindFunc(a.subscriberLink(false), a.limitRequests(&a.privacyIPLimit))
	public.POST("/subscription/wipe/{subID}", asHandler(a.hasRecordIDRE(a.hasSubRE(a.privacyAction("wipe", a.WipeSubscriberData)), "subID"))).BindFunc(a.subscriberLink(false), a.limitRequests(&a.privacyIPLimit))

	public.GET("/s/{campID}/{subID}", asHandler(noIndexRE(a.hasRecordIDRE(a.hasSubRE(a.SubscriptionPage), "campID", "subID")))).BindFunc(a.subscriberLink(true))
	public.POST("/s/{campID}/{subID}", asHandler(a.hasRecordIDRE(a.hasSubRE(a.SubscriptionPrefs), "campID", "subID"))).BindFunc(a.subscriberLink(true))
	public.GET("/o/{subID}", asHandler(noIndexRE(a.hasRecordIDRE(a.hasSubRE(a.OptinPage), "subID")))).BindFunc(a.subscriberLink(true))
	public.POST("/o/{subID}", asHandler(a.hasRecordIDRE(a.hasSubRE(a.OptinPage), "subID"))).BindFunc(a.subscriberLink(true))

	public.GET("/link/{linkUUID}/{campUUID}/{subUUID}", asHandler(noIndexRE(a.hasUUIDRE(a.LinkRedirect, "linkUUID", "campUUID", "subUUID")))).BindFunc(a.subscriberLink(true))
	public.GET("/l/{linkID}/{campID}/{subID}", asHandler(noIndexRE(a.hasRecordIDRE(a.LinkRedirect, "linkID", "campID", "subID")))).BindFunc(a.subscriberLink(true))
	public.GET("/tx/link/{linkUUID}/{msgUUID}", asHandler(noIndexRE(a.hasUUIDRE(a.TxLinkRedirect, "linkUUID", "msgUUID"))))
	public.GET("/tx/{msgUUID}/px.png", asHandler(noIndexRE(a.hasUUIDRE(a.RegisterTxMessageView, "msgUUID"))))
	public.GET("/campaign/{campUUID}/{subUUID}", asHandler(noIndexRE(a.hasUUIDRE(a.ViewCampaignMessage, "campUUID", "subUUID")))).BindFunc(a.subscriberLink(true))
	public.GET("/campaign/{campUUID}/{subUUID}/px.png", asHandler(noIndexRE(a.hasUUIDRE(a.RegisterCampaignView, "campUUID", "subUUID")))).BindFunc(a.subscriberLink(true))

	public.GET("/m/{campID}/{subID}", asHandler(noIndexRE(a.hasRecordIDRE(a.ViewCampaignMessage, "campID", "subID")))).BindFunc(a.subscriberLink(true))
	public.GET("/v/{campID}/{subID}/px.png", asHandler(noIndexRE(a.hasRecordIDRE(a.RegisterCampaignView, "campID", "subID")))).BindFunc(a.subscriberLink(true))

	if a.cfg.EnablePublicArchive {
		gz := compressMiddleware()
		public.GET("/archive", asHandler(a.CampaignArchivesPage)).Bind(gz)
		public.GET("/archive.xml", asHandler(a.GetCampaignArchivesFeed)).Bind(gz)
		public.GET("/archive/{id}", asHandler(a.CampaignArchivePage)).Bind(gz)
		public.GET("/archive/latest", asHandler(a.CampaignArchivePageLatest)).Bind(gz)
	}

	public.GET("/public/custom.css", asHandler(serveCustomAppearance("public.custom_css")))
	public.GET("/public/custom.js", asHandler(serveCustomAppearance("public.custom_js")))
	public.GET("/health", asHandler(a.HealthCheck))
}

// AdminPage is the root handler that renders the Javascript admin frontend.
func serveAdminSPAFallback(a *App) func(e *pbcore.RequestEvent) error {
	adminFS := mustSubFS(a.fs, "/admin")
	return func(e *pbcore.RequestEvent) error {
		if a.isSetupRequired() {
			return e.Redirect(http.StatusFound, path.Join(uriAdmin, "/setup"))
		}
		// index.html references hashed bundles, so it must always be revalidated.
		e.Response.Header().Set("Cache-Control", "no-cache")
		return e.FileFS(adminFS, "index.html")
	}
}

// HealthCheck is a healthcheck endpoint that returns a 200 response.
func (a *App) HealthCheck(re *pbcore.RequestEvent) error {
	return okJSON(re, true)
}

// serveCustomAppearance serves the given custom CSS/JS appearance blob
// meant for customizing public and admin pages from the admin settings UI.
func serveCustomAppearance(name string) func(*pbcore.RequestEvent) error {
	return func(re *pbcore.RequestEvent) error {
		app := getApp(re)
		if app == nil {
			return apperr.Internal("app unavailable")
		}

		var (
			out []byte
			hdr string
		)

		switch name {
		case "admin.custom_css":
			out = app.cfg.Appearance.AdminCSS
			hdr = "text/css; charset=utf-8"

		case "admin.custom_js":
			out = app.cfg.Appearance.AdminJS
			hdr = "application/javascript; charset=utf-8"

		case "public.custom_css":
			out = app.cfg.Appearance.PublicCSS
			hdr = "text/css; charset=utf-8"

		case "public.custom_js":
			out = app.cfg.Appearance.PublicJS
			hdr = "application/javascript; charset=utf-8"
		}

		return writeCachedBlob(re, hdr, contentETag(out), out)
	}
}

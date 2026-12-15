package main

import (
	"encoding/json"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/auth"
	"io"
	"os"
	"strings"

	"github.com/compdani/list_pocket/internal/subimporter"
	"github.com/compdani/list_pocket/models"
)

// ImportSubscribers handles the uploading and bulk importing of
// a ZIP file of one or more CSV files.
func (a *App) ImportSubscribers(re *pbcore.RequestEvent) error {
	// Is an import already running?
	if a.importer.GetStats().Status == subimporter.StatusImporting {
		return apperr.BadRequest(a.i18n.T("import.alreadyRunning"))
	}

	// Unmarshal the JSON params.
	var opt subimporter.SessionOpt
	if err := json.Unmarshal([]byte(re.Request.FormValue("params")), &opt); err != nil {
		return apperr.BadRequest(a.i18n.Ts("import.invalidParams", "error", err.Error()))
	}
	a.log.Printf("import subscribers: received mode=%q sub_status=%q delim=%q list_ids=%v list_record_ids=%v overwrite_userinfo=%v overwrite_subscription_status=%v",
		opt.Mode, opt.SubStatus, opt.Delim, opt.ListIDs, opt.ListRecordIDs, opt.OverwriteUserInfo, opt.OverwriteSubStatus)

	// Validate mode.
	if opt.Mode != subimporter.ModeSubscribe && opt.Mode != subimporter.ModeBlocklist {
		return apperr.BadRequest(a.i18n.T("import.invalidMode"))
	}

	// If no status is specified, pick a default one.
	if opt.SubStatus == "" {
		switch opt.Mode {
		case subimporter.ModeSubscribe:
			opt.SubStatus = models.SubscriptionStatusUnconfirmed
		case subimporter.ModeBlocklist:
			opt.SubStatus = models.SubscriptionStatusUnsubscribed
		}
	}

	if opt.SubStatus != models.SubscriptionStatusUnconfirmed &&
		opt.SubStatus != models.SubscriptionStatusConfirmed &&
		opt.SubStatus != models.SubscriptionStatusUnsubscribed {
		return apperr.BadRequest(a.i18n.T("import.invalidSubStatus"))
	}

	if len(opt.Delim) != 1 {
		return apperr.BadRequest(a.i18n.T("import.invalidDelim"))
	}

	if err := a.checkImportPerms(auth.GetUserRE(re), &opt); err != nil {
		return err
	}

	// Open the HTTP file.
	if err := re.Request.ParseMultipartForm(32 << 20); err != nil {
		return apperr.BadRequest(a.i18n.Ts("import.invalidFile", "error", err.Error()))
	}
	// Remove spooled temp parts as soon as this handler is done with them.
	defer re.Request.MultipartForm.RemoveAll()
	_, file, err := re.Request.FormFile("file")
	if err != nil {
		return apperr.BadRequest(a.i18n.Ts("import.invalidFile", "error", err.Error()))
	}
	a.log.Printf("import subscribers: file=%q size=%d", file.Filename, file.Size)

	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	// Copy it to a temp location.
	out, err := os.CreateTemp("", "listpocket")
	if err != nil {
		return apperr.Internal(a.i18n.Ts("import.errorCopyingFile", "error", err.Error()))
	}
	tmpPath := out.Name()
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return apperr.Internal(a.i18n.Ts("import.errorCopyingFile", "error", err.Error()))
	}

	// Start the importer session.
	opt.Filename = file.Filename
	sess, err := a.importer.NewSession(opt)
	if err != nil {
		_ = os.Remove(tmpPath)
		return apperr.Internal(a.i18n.Ts("import.errorStarting", "error", err.Error()))
	}
	go sess.Start()

	delim := rune(opt.Delim[0])
	if strings.HasSuffix(strings.ToLower(file.Filename), ".csv") {
		go func() {
			defer os.Remove(tmpPath)
			_ = sess.LoadCSV(tmpPath, delim)
		}()
	} else {
		// Only 1 CSV from the ZIP is considered. If multiple files have
		// to be processed, counting the net number of lines (to track progress),
		// keeping the global import state (failed / successful) etc. across
		// multiple files becomes complex. Instead, it's just easier for the
		// end user to concat multiple CSVs (if there are multiple in the first)
		// place and upload as one in the first place.
		dir, files, err := sess.ExtractZIP(tmpPath, 1)
		_ = os.Remove(tmpPath)
		if err != nil {
			// Release the Start() goroutine waiting on the session queue.
			sess.Fail()
			return apperr.Internal(a.i18n.Ts("import.errorProcessingZIP", "error", err.Error()))
		}

		go func() {
			defer os.RemoveAll(dir)
			_ = sess.LoadCSV(dir+"/"+files[0], delim)
		}()
	}

	return okJSON(re, a.importer.GetStats())
}

// GetImportSubscribers returns import statistics.
func (a *App) GetImportSubscribers(re *pbcore.RequestEvent) error {
	s := a.importer.GetStats()
	return okJSON(re, s)
}

// GetImportSubscriberStats returns import statistics.
func (a *App) GetImportSubscriberStats(re *pbcore.RequestEvent) error {
	return okJSON(re, string(a.importer.GetLogs()))
}

// StopImportSubscribers sends a stop signal to the importer.
// If there's an ongoing import, it'll be stopped, and if an import
// is finished, it's state is cleared.
func (a *App) StopImportSubscribers(re *pbcore.RequestEvent) error {
	a.importer.Stop()
	return okJSON(re, a.importer.GetStats())
}

// checkImportPerms enforces list-scoped permissions on an import. The user
// must be able to manage every target list. Actions that reach beyond those
// lists need lists:manage_all: blocklisting (it blocklists the subscriber
// everywhere) and overwriting user info (the name and attributes are shared
// by all of the subscriber's lists).
func (a *App) checkImportPerms(user auth.User, opt *subimporter.SessionOpt) error {
	if user.HasPerm(auth.PermListManageAll) {
		return nil
	}

	denied := func(name string) error {
		return apperr.Forbidden(a.i18n.Ts("globals.messages.permissionDenied", "name", name))
	}

	if opt.Mode == subimporter.ModeBlocklist {
		return denied(auth.PermListManageAll)
	}
	if opt.Overwrite || opt.OverwriteUserInfo {
		return denied(auth.PermListManageAll)
	}

	// Legacy integer list IDs: resolve them so they are checked like record IDs.
	listRecordIDs := append([]string{}, opt.ListRecordIDs...)
	if len(opt.ListIDs) > 0 {
		ids, err := a.core.SQLiteListRecordIDs(opt.ListIDs, nil)
		if err != nil {
			return apperr.BadRequest(a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
		listRecordIDs = append(listRecordIDs, ids...)
	}

	// Without a list, imported subscribers would land outside every list the
	// user can see, and existing subscribers would be matched across lists.
	if len(listRecordIDs) == 0 {
		return apperr.BadRequest(a.i18n.T("subscribers.errorNoListsGiven"))
	}

	if err := user.HasListPerm(auth.PermTypeManage, listRecordIDs...); err != nil {
		return denied(auth.PermListManage)
	}
	return nil
}

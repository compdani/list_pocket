package main

import (
	"context"
	"fmt"
	"github.com/compdani/list_pocket/internal/subscriberlinks"
	"html/template"
	"io"
	iofs "io/fs"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/compdani/list_pocket/internal/migrations"

	"ganigeorgiev.com/pocketbase/pocketbase"
	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/plugins/migratecmd"
	"github.com/compdani/list_pocket/internal/auth"
	"github.com/compdani/list_pocket/internal/bounce"
	"github.com/compdani/list_pocket/internal/buflog"
	"github.com/compdani/list_pocket/internal/campaignledger"
	"github.com/compdani/list_pocket/internal/captcha"
	"github.com/compdani/list_pocket/internal/config"
	"github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/internal/events"
	"github.com/compdani/list_pocket/internal/i18n"
	"github.com/compdani/list_pocket/internal/manager"
	"github.com/compdani/list_pocket/internal/media"
	"github.com/compdani/list_pocket/internal/messenger/email"
	"github.com/compdani/list_pocket/internal/messenger/quo"
	"github.com/compdani/list_pocket/internal/messenger/whatsapp"
	"github.com/compdani/list_pocket/internal/paginator"
	"github.com/compdani/list_pocket/internal/pbdb"
	"github.com/compdani/list_pocket/internal/plugins"
	"github.com/compdani/list_pocket/internal/subimporter"
	"github.com/compdani/list_pocket/models"
	pbadapter "github.com/compdani/pocketbase-mcp/adapters/pocketbase"
	"github.com/joho/godotenv"
)

// App contains the "global" shared components, controllers and fields.
type App struct {
	cfg        *Config
	urlCfg     *UrlConfig
	fs         iofs.FS
	db         *pbdb.DB
	core       *core.Core
	manager    *manager.Manager
	messengers []manager.Messenger
	emailMsgr  manager.Messenger
	importer   *subimporter.Importer
	auth       *auth.Auth
	media      media.Store
	bounce     *bounce.Manager
	plugins    *plugins.Manager
	whatsapp   *whatsapp.Messenger
	flows      *flowEngine
	chatgpt    *chatgptService

	whatsappTemplates  whatsAppTemplateCache
	langs              langCache
	tracking           trackingQueue
	bgMail             *bgMailer
	authLimit          rollingLimit
	publicSubLimit     rollingLimit
	profileLimit       rollingLimit
	resetMailLimit     rollingLimit
	privacyMailLimit   rollingLimit
	privacyIPLimit     rollingLimit
	campTpls           campaignTplCache
	fromEmails         fromEmailCache
	assistantToolCache assistantToolCache
	captcha            *captcha.Captcha
	i18n               *i18n.I18n
	pg                 *paginator.Paginator
	events             *events.Events
	aiBuilder          *aiBuilderService
	log                *log.Logger
	bufLog             *buflog.BufLog
	pb                 *pocketbase.PocketBase
	mcp                *pbadapter.Server
	tpl                *template.Template
	renderer           *tplRenderer

	about         about
	fnOptinNotify func(models.Subscriber, []int) (int, error)

	// Channel for passing reload signals.
	chReload chan os.Signal

	// Global variable that stores the state indicating that a restart is required
	// after a settings update.
	needsRestart bool

	// First time installation with no user records in the DB. Needs user setup.
	needsUserSetup bool

	// Global state that stores data on an available remote update.
	update *AppUpdate
	sync.Mutex
	shutdownOnce sync.Once
	cronJobs     *backgroundCallbacks

	// chatReloads scopes background chat-catalog reloads to the app's
	// lifetime. shutdownApp stops it before anything else is torn down, so a
	// reload can't read PocketBase after it is reset. The zero value is
	// usable: the scope starts on its first schedule, which keeps every App
	// built directly in a test working without extra wiring.
	chatReloads chatReloadScope
}

// chatReloadScope is the lifetime of the app's background chat-catalog
// reloads. schedule starts the scope lazily and registers one unit of work;
// stop cancels the scope and waits for every registered reload. Holding mu
// across both the stopped check and wg.Add is what makes stop and schedule
// race-free: once stop has set stopped, no new work can be registered, so the
// Wait that follows can't miss a goroutine.
type chatReloadScope struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool
	wg      sync.WaitGroup
}

// schedule returns the scope's context and true when a reload may start, or
// false when the scope has been stopped (including by a previous shutdown).
func (s *chatReloadScope) schedule() (context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return nil, false
	}
	if s.ctx == nil {
		s.ctx, s.cancel = context.WithCancel(context.Background())
	}
	s.wg.Add(1)
	return s.ctx, true
}

// done registers one finished unit of work from schedule.
func (s *chatReloadScope) done() {
	s.wg.Done()
}

// stop cancels the scope and waits for the reloads it registered to return.
// Cancellation is what makes that wait short: an in-flight /models fetch is
// abandoned by its context. A nil scope is already stopped.
func (s *chatReloadScope) stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.stopped = true
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

var (
	// Buffered log writer for storing N lines of log entries for the UI.
	evStream = events.New()
	bufLog   = buflog.New(5000)
	lo       = log.New(io.MultiWriter(os.Stdout, bufLog, evStream.ErrWriter()), "", log.Ldate|log.Ltime|log.Lmicroseconds|log.Lshortfile)

	ko = config.New()
	fs iofs.FS
	db *pbdb.DB
	pb *pocketbase.PocketBase

	// Compile-time variables.
	buildString   string
	versionString string

	// If these are set in build ldflags and static assets (*.sql, config.toml.sample. ./frontend)
	// are not embedded (in make dist), these paths are looked up. The default values before, when not
	// overridden by build flags, are relative to the CWD at runtime.
	appDir      string = "."
	frontendDir string = "frontend/dist"
)

// bootstrapRuntime performs process startup explicitly, so importing the package
// in tests never reads configuration, parses flags, or opens runtime resources.
func bootstrapRuntime() {

	// In local/dev mode, load environment variables from .env.
	tempIsProd := os.Getenv("is_prod")
	if strings.ToLower(strings.TrimSpace(tempIsProd)) != "true" {
		if err := godotenv.Load(); err != nil {
			lo.Fatal("Error loading .env file")
		}
	}

	// Initialize commandline flags.
	initFlags(ko)

	// Display version.
	if ko.Bool("version") {
		fmt.Println(buildString)
		os.Exit(0)
	}

	lo.Println(buildString)

	// Generate new config.
	if ko.Bool("new-config") {
		path := ko.Strings("config")[0]
		if err := newConfigFile(path); err != nil {
			lo.Println(err)
			os.Exit(1)
		}
		lo.Printf("generated %s. Edit the file and run the app (migrations apply on serve).", path)
		os.Exit(0)
	}

	// Load config files to pick up the database settings first.
	initConfigFiles(ko.Strings("config"), ko)

	// Load environment variables and merge into the loaded config.
	// LISTPOCKET_foo__bar -> foo.bar (double underscore becomes dot for nested config)
	// LISTPOCKET_static_dir -> static-dir (top-level keys with underscore become hyphen for CLI flags)
	if err := ko.LoadEnv("LISTPOCKET_"); err != nil {
		lo.Fatalf("error loading config from env: %v", err)
	}

	// Deprecated listmonk installer flags: migrations run via PocketBase serve/startup.
	if ko.Bool("install") {
		lo.Printf("--install is deprecated: app migrations run automatically on serve/startup")
		os.Exit(0)
	}
	if ko.Bool("upgrade") {
		lo.Printf("--upgrade is deprecated: app migrations run automatically on serve/startup")
		os.Exit(0)
	}

	// Create PocketBase (bootstrap happens in pb.Start()).
	pb = initPocketBase()
	migratecmd.MustRegister(pb, pb.RootCmd, migratecmd.Config{
		Automigrate: false, // disable automigrate to prevent accidental migration file creation in production
	})

	// Initialize the embedded filesystem with static assets (no DB required).
	fs = initFS(appDir, frontendDir, ko.String("static-dir"), ko.String("i18n-dir"))
}

func main() {
	bootstrapRuntime()
	var (
		app   *App
		appMu sync.Mutex
	)

	pb.OnBootstrap().BindFunc(func(e *pbcore.BootstrapEvent) error {
		if err := e.Next(); err != nil {
			return err
		}

		// App migrations must run before settings/DB-dependent wiring.
		// apis.Serve also runs migrations; a second pass is a no-op for applied ones.
		if err := pb.RunAppMigrations(); err != nil {
			return fmt.Errorf("run app migrations: %w", err)
		}

		db = initDB()
		initSettings(ko)
		return nil
	})

	campaignledger.RegisterHooks(pb)

	chReload := make(chan os.Signal, 1)
	signal.Notify(chReload, syscall.SIGHUP)
	startSIGHUPReload(chReload, func() {
		appMu.Lock()
		a := app
		appMu.Unlock()
		shutdownApp(a)
		if pb != nil {
			_ = pb.ResetBootstrapState()
		}
		if db != nil {
			_ = db.Close()
		}
	})

	pb.OnServe().BindFunc(func(se *pbcore.ServeEvent) error {
		appMu.Lock()
		if app == nil {
			app = wireApp(chReload)
		}
		a := app
		appMu.Unlock()

		if err := registerServeRoutes(se, a); err != nil {
			return err
		}
		return se.Next()
	})

	pb.OnTerminate().BindFunc(func(e *pbcore.TerminateEvent) error {
		appMu.Lock()
		a := app
		appMu.Unlock()
		shutdownApp(a)
		return e.Next()
	})

	ensureDefaultServeArgs()

	if err := pb.Start(); err != nil {
		lo.Fatalf("error starting pocketbase: %v", err)
	}
}

// wireApp constructs the application services after PocketBase bootstrap/settings load.
func wireApp(chReload chan os.Signal) *App {
	cfg := initConstConfig(ko)
	urlCfg := initUrlConfig(ko)
	links, err := subscriberlinks.Load(pb, urlCfg.RootURL, ko.Bool("privacy.require_signed_links"))
	if err != nil {
		lo.Fatalf("load subscriber link key: %v", err)
	}
	urlCfg.Links = links
	i18n := initI18n(ko.MustString("app.lang"), fs)
	mediaStore := initMediaStore(ko)
	bgMail := &bgMailer{}
	fbOptinNotify := makeOptinNotifyHook(ko.Bool("privacy.unsubscribe_header"), ko.Int("privacy.optin_throttle_minutes"), urlCfg, db, i18n, bgMail.send)
	// Keep public signups pending even if a confirmation is already on its way.
	// Explicit admin resends use the original hook so the UI can report the limit.
	coreSvc := initCore(func(sub models.Subscriber, ids []int) (int, error) {
		n, err := fbOptinNotify(sub, ids)
		if err == errOptinThrottled {
			return n, nil
		}
		return n, err
	}, db, i18n, ko)
	authn := initAuth(coreSvc, pb, ko)
	msgrs := append(initSMTPMessengers(), initPostbackMessengers(ko)...)
	mgr := initCampaignManager(msgrs, db, urlCfg, coreSvc, mediaStore, i18n, ko)
	importer := initImporter(db, coreSvc, i18n, ko)

	var bounceMgr *bounce.Manager
	var emailMsgr *email.Emailer

	bindDeliverySettings(pb)
	mgr.SetSMSRateLimits(func() models.TextMessagingSendLimits {
		return deliverySMS(pb).SendLimits
	})
	tm := loadTextMessagingSettingsFromPB(pb)
	if p := tm.QuoProvider(); p != nil && p.Enabled && strings.TrimSpace(p.APIKey) != "" {
		qm := quo.NewMessenger(func() models.TextMessagingSettings {
			return deliverySMS(pb)
		})
		if err := mgr.AddMessenger(qm); err != nil {
			lo.Printf("register quo messenger: %v", err)
		} else {
			msgrs = append(msgrs, qm)
		}
	}

	// WhatsApp is always registered, before the manager starts, so saving its settings
	// never has to add a messenger while workers are running. The channel's behaviour
	// depends on the provider, which is why changing it restarts the app.
	waSettings := loadWhatsAppSettingsFromPB(pb)
	models.RegisterChannel(models.WhatsAppChannelSpec(waSettings))
	whatsappMsgr := whatsapp.NewMessenger(func() models.WhatsAppSettings {
		return deliverySettings(pb, models.ListPocketSettingsTypeWhatsApp, readWhatsAppSettings)
	}, coreSvc, lo)
	if err := mgr.AddMessenger(whatsappMsgr); err != nil {
		lo.Printf("register whatsapp messenger: %v", err)
	} else {
		msgrs = append(msgrs, whatsappMsgr)
	}

	// Plugins load before the manager starts, so registering their messengers
	// can't race its workers.
	pluginMgr, pluginMsgrs := initPlugins(ko, pb, coreSvc, mgr, cfg)
	msgrs = append(msgrs, pluginMsgrs...)

	if ko.Bool("bounce.enabled") {
		bounceMgr = initBounceManager(coreSvc.RecordBounce, lo, ko)
	}

	for _, m := range msgrs {
		if m.Name() == "email" {
			emailMsgr = m.(*email.Emailer)
		}
	}

	initNotifs(fs, i18n, emailMsgr, urlCfg, ko)
	initTxTemplates(mgr, coreSvc)

	if ko.Bool("bounce.enabled") && bounceMgr != nil {
		go bounceMgr.Run()
	}

	cronJobs := &backgroundCallbacks{}
	initCron(pb, coreSvc, db, mgr, cronJobs)

	if !ko.Bool("passive") {
		if err := cronJobs.Add(pb, "whatsapp-channel-posts", "* * * * *", whatsappMsgr.PublishDuePosts); err != nil {
			lo.Printf("error initializing WhatsApp channel posts cron: %v", err)
		}
	}

	if ko.Bool("passive") {
		lo.Println("running in passive mode. won't process campaigns or workflow runs.")
	} else {
		go mgr.Run()
	}

	if err := ensureSuperAdminRolePermissions(coreSvc, cfg); err != nil {
		lo.Fatalf("error ensuring super admin permissions: %v", err)
	}

	hasUser, err := refreshAuthCache(authn)
	if err != nil {
		lo.Fatalf("error caching users: %v", err)
	}

	tpl := parsePublicTemplates(i18n, urlCfg, fs)
	renderer := newTplRenderer(tpl, cfg, urlCfg, i18n)

	app := &App{
		cronJobs:   cronJobs,
		cfg:        cfg,
		urlCfg:     urlCfg,
		fs:         fs,
		db:         db,
		core:       coreSvc,
		manager:    mgr,
		messengers: msgrs,
		importer:   importer,
		auth:       authn,
		media:      mediaStore,
		bounce:     bounceMgr,
		plugins:    pluginMgr,
		whatsapp:   whatsappMsgr,
		captcha:    initCaptcha(),
		i18n:       i18n,
		log:        lo,
		events:     evStream,
		aiBuilder:  newAIBuilderService(newAIBuilderProvider(), lo),
		bufLog:     bufLog,
		pb:         pb,
		tpl:        tpl,
		renderer:   renderer,

		pg: paginator.New(paginator.Opt{
			DefaultPerPage: 20,
			MaxPerPage:     50,
			NumPageNums:    10,
			AllowAll:       true,
		}),

		fnOptinNotify: fbOptinNotify,
		bgMail:        bgMail,
		about:         initAbout(db),
		chReload:      chReload,

		needsUserSetup: !hasUser,
	}
	if emailMsgr != nil {
		app.emailMsgr = emailMsgr
	}
	app.bindPasswordLimit()
	evStream.SetPublishHook(app.publishRealtimeEvent)
	app.chatgpt = newChatGPTService(pb)
	app.initFlows(ko.Bool("passive"))
	app.aiBuilder.provider = &aiBuilderRouter{app: app, fallback: app.aiBuilder.provider}

	if ko.Bool("app.check_updates") {
		go app.checkUpdates(versionString, time.Hour*24)
	}

	return app
}

func shutdownApp(app *App) {
	if app == nil {
		return
	}
	app.shutdownOnce.Do(func() {
		// Background chat-catalog reloads may be waiting on a provider's
		// /models and then read the database. Cancel and join them before
		// anything below is torn down (the SIGHUP path resets PocketBase's
		// bootstrap state right after shutdownApp returns).
		app.chatReloads.stop()
		if app.manager != nil {
			app.manager.BeginShutdown()
		}
		if app.pb != nil {
			app.pb.Cron().Stop()
		}
		app.cronJobs.StopAndWait()
		if app.flows != nil && app.flows.cancel != nil {
			app.flows.cancel()
			if app.flows.queue != nil {
				app.flows.queue.Wait()
			}
		}
		if app.bounce != nil {
			app.bounce.Stop()
		}
		app.waitTracking()
		app.waitBackgroundMail()
		if app.manager != nil {
			app.manager.Close()
		}
		for _, m := range app.messengers {
			m.Close()
		}
	})
}

func ensureSuperAdminRolePermissions(core *core.Core, cfg *Config) error {
	roles, err := core.GetRoles()
	if err != nil {
		return err
	}

	perms := make([]string, 0, len(cfg.Permissions))
	for p := range cfg.Permissions {
		perms = append(perms, p)
	}

	for _, role := range roles {
		if role.ID != auth.SuperAdminRoleID && (!role.Name.Valid || role.Name.String != "Super Admin") {
			continue
		}

		if sameStringSetMain([]string(role.Permissions), perms) {
			return nil
		}

		role.Permissions = perms
		_, err := core.UpdateUserRole(role.RecordID, role)
		return err
	}

	return nil
}

func sameStringSetMain(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	if len(a) == 0 {
		return true
	}

	seen := make(map[string]int, len(a))
	for _, v := range a {
		seen[v]++
	}

	for _, v := range b {
		n, ok := seen[v]
		if !ok || n == 0 {
			return false
		}
		seen[v]--
	}

	return true
}

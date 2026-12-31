// Package server is Swarble's web side, built on gin: a JSON API under
// /api, and the web UI at every other path.
//
// This file sets up gin and lists every route. The handlers of each
// resource are in a file of their own (auth.go for setting up and signing
// in, then agents.go, agentmemory.go, runs.go, schedules.go, artifacts.go,
// memory.go, librarian.go, secrets.go,
// repositories.go, integrations.go, runners.go, access.go, data.go,
// users.go, settings.go, restart.go, updates.go and the rest); modules.go turns the
// modules on and off, and adds each one's API under /api/m/<ID>;
// providermodels.go asks the AI providers for their models,
// middleware.go checks who is signed in, to which organization, and what
// their role there lets them do, ui.go serves
// the web UI, and helpers.go reads requests and writes errors for the
// handlers.
package server

import (
	"crypto/rand"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/artifacts"
	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/store"
	"github.com/swarble/swarble/internal/update"
)

// server is what the handlers work with.
type server struct {
	store   *store.Store
	queue   *runner.Queue
	host    Host
	signIns *limiter           // failed sign-ins and passwords, by address
	models  *modelCache        // the AI providers' models, as they listed them lately
	sources *artifacts.Fetcher // fetches the data of artifacts' pages
	pageKey []byte             // signs the addresses of artifacts' pages (see pageURL)
	modules module.List        // the modules Swarble has, on or off
	updates *update.Checker    // what the latest release of Swarble is
	// installing is held while an update is installed: one at a time.
	installing sync.Mutex
	// runnerInstalls is the install of a runner going on, or the last.
	runnerInstalls *runnerInstalls
	// runnerSignIns is the sign-in of a runner going on, or the last.
	runnerSignIns *runnerSignIns
}

// Host is what the server knows of how Swarble runs on this computer.
type Host struct {
	// Restart starts Swarble again, as a new process; nil if it can't. It
	// returns at once: the restart comes after the request is answered.
	Restart func()
	// Docker is true in Swarble's Docker image, where people run the
	// runners' commands through docker compose exec.
	Docker bool
	// Bots hears the Telegram integrations' bots; nil in tests that need
	// none.
	Bots *integrations.Bots
	// Modules are the modules Swarble has, on or off, whose tables the
	// queue has built (see runner.Queue.UseModules).
	Modules module.List
	// Artifacts are on: their API and their pages' files are served, and
	// GET /api/info says so to the web UI, which shows them only then (see
	// cli.ArtifactsEnv).
	Artifacts bool
	// Version is this swarble's version: a release's tag, or dev.
	Version string
	// Program is the swarble program Swarble runs, which installing an
	// update replaces; "" where it can't update itself (in Docker, say).
	Program string
	// Updates finds the latest release of Swarble; nil for one that asks
	// GitHub (see update.Checker).
	Updates *update.Checker
	// MacApp is where Swarble for Mac says where it is (update.AppFile), on
	// a Mac; "" elsewhere.
	MacApp string
	// Updater is the folder through which Swarble asks the swarble-update
	// service to install a release (see update.Request), on a server whose
	// install.sh made that service; "" elsewhere.
	Updater string
	// Clone is the folder of Swarble's compose.yaml, which Docker Compose
	// runs Swarble's container from, as compose.yaml passes it; "" if it
	// isn't known.
	Clone string
	// SetupCode is what someone setting up a new Swarble gives, unless they
	// open it on the computer it runs on (fromThisComputer); "" asks for
	// none. SetupCodeFile is where it is kept, which setting up removes.
	SetupCode     string
	SetupCodeFile string
	// Image is the published image Swarble runs in, swarblehq/swarble,
	// which a newer one pulled updates; "" in an image built from the code
	// or a release (Clone's folder builds it again).
	Image string
}

// New returns the handler of the API, with the web UI in ui at every other
// path.
func New(st *store.Store, q *runner.Queue, ui fs.FS, host Host) http.Handler {
	// gin's debug mode prints every route at start. GIN_MODE=debug brings
	// it back.
	if os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	s := &server{store: st, queue: q, host: host, signIns: newLimiter(), models: newModelCache(), sources: artifacts.New(st), pageKey: make([]byte, 32), modules: host.Modules, updates: host.Updates, runnerInstalls: &runnerInstalls{}, runnerSignIns: &runnerSignIns{}}
	if s.updates == nil {
		s.updates = update.NewChecker(host.Version)
	}
	rand.Read(s.pageKey)

	r := gin.New()
	// The address of a request is its connection's: Swarble trusts no
	// proxy's X-Forwarded-For.
	r.SetTrustedProxies(nil)
	r.Use(gin.Recovery(), securityHeaders)

	api := r.Group("/api", s.withLanguage)

	// Anyone: what the pages before signing in need.
	api.GET("/state", s.state)
	api.POST("/setup", s.setup)
	api.POST("/signin", s.signIn)
	api.POST("/signout", s.signOut)
	api.GET("/join/:token", s.getInvite)
	api.POST("/join/:token", s.join)

	// Everyone signed in who is a member of the organization, whatever their
	// role: what working in the office takes (see models.Roles).
	in := api.Group("", s.signedIn)
	in.GET("/info", s.info)
	in.GET("/templates", s.listTemplates)
	in.GET("/models", s.listModels)
	in.PUT("/me", s.updateMe)
	in.GET("/users", s.listUsers)

	in.GET("/attention", s.attention)
	in.GET("/agents", s.listAgents)
	in.GET("/agents/:id", s.getAgent)
	in.GET("/agents/:id/memory", s.getAgentMemory)
	in.GET("/agents/:id/memory/topics/:name", s.getAgentTopic)
	in.GET("/agents/:id/skills", s.listSkills)
	in.GET("/agents/:id/schedules", s.listAgentSchedules)
	in.GET("/schedules", s.listSchedules)

	in.GET("/files", s.listFiles)
	in.POST("/files", s.uploadFiles)
	in.GET("/files/raw", s.getFile)
	in.GET("/files/recent", s.recentFiles)

	in.GET("/agents/:id/runs", s.listRuns)
	in.POST("/agents/:id/runs", s.createRun) // running a skill needs an editor (see createRun)
	in.GET("/feed", s.feed)
	in.GET("/feed/:id", s.feedPost)
	in.POST("/feed/:id/stop", s.stopPost)
	in.GET("/runs/:id", s.getRun)
	in.POST("/runs/:id/replies", s.createReply)
	in.POST("/runs/:id/stop", s.stopRun)

	in.GET("/questions", s.listQuestions)
	in.POST("/questions/:id/answer", s.answerQuestion)
	in.POST("/questions/:id/cancel", s.cancelQuestion)

	in.GET("/messages", s.listMessages)
	in.POST("/messages", s.createMessage)
	in.DELETE("/messages/:id", s.deleteMessage) // its writer's, or an admin's

	in.POST("/reads", s.markRead)

	in.GET("/memory", s.listMemory)
	in.GET("/memory/:name", s.getNote)
	in.GET("/memory/:name/raw", s.getMemoryFile)
	in.GET("/memory/:name/versions", s.noteVersions)
	in.GET("/memory/:name/versions/:id", s.noteVersion)
	in.GET("/memory-budget", s.memoryBudget)
	in.GET("/librarian", s.getLibrarian)
	in.GET("/suggestions", s.listSuggestions)
	in.GET("/rules", s.getRules)

	in.GET("/repositories", s.listRepositories)
	in.GET("/integrations", s.listIntegrations)
	in.GET("/budget", s.getBudget)
	in.GET("/modules", s.listModules)

	if host.Artifacts {
		in.GET("/artifacts", s.listArtifacts)
		in.GET("/artifacts/:id", s.getArtifact)
		in.GET("/artifacts/:id/data", s.artifactData)
		in.POST("/artifacts/:id/data", s.artifactData)
	}

	// Editors, admins and owners: the agents, their skills and schedules,
	// the memory, and deleting files and artifacts.
	editor := in.Group("", atLeast(models.RoleEditor))
	editor.POST("/agents", s.createAgent)
	editor.PUT("/agents/:id", s.updateAgent)
	editor.PUT("/agents/:id/memory", s.saveAgentMemory)
	editor.PUT("/agents/:id/memory/topics/:name", s.saveAgentTopic)
	editor.DELETE("/agents/:id/memory/topics/:name", s.deleteAgentTopic)

	editor.POST("/agents/:id/skills", s.createSkill)
	editor.PUT("/agents/:id/skills/:skill", s.updateSkill)
	editor.DELETE("/agents/:id/skills/:skill", s.deleteSkill)

	editor.POST("/agents/:id/schedules", s.createSchedule)
	editor.PUT("/schedules/:id", s.updateSchedule)
	editor.DELETE("/schedules/:id", s.deleteSchedule)
	editor.POST("/schedules/:id/run", s.runSchedule)

	editor.DELETE("/files", s.deleteFile)

	editor.POST("/memory", s.uploadMemory)
	editor.PUT("/memory/:name", s.saveNote)
	editor.DELETE("/memory/:name", s.deleteMemoryFile)
	editor.POST("/memory/:name/versions/:id/restore", s.restoreNote)
	editor.POST("/suggestions/:id/accept", s.acceptSuggestion)
	editor.POST("/suggestions/:id/decline", s.declineSuggestion)

	if host.Artifacts {
		editor.POST("/artifacts/:id/restore", s.restoreArtifact)
		editor.DELETE("/artifacts/:id", s.deleteArtifact)
	}

	editor.GET("/secrets", s.listSecrets) // to pick them for agents

	// Admins and owners: the people (owners only by owners, see users.go),
	// what agents run on and may do, and the server.
	admin := in.Group("", atLeast(models.RoleAdmin))
	admin.DELETE("/agents/:id", s.deleteAgent)

	admin.PUT("/users/:id", s.updateUser)
	admin.DELETE("/users/:id", s.deleteUser)

	admin.GET("/invites", s.listInvites)
	admin.POST("/invites", s.createInvite)
	admin.DELETE("/invites/:id", s.cancelInvite)

	admin.GET("/providers", s.listProviders)
	admin.PUT("/providers/:id", s.updateProvider)
	admin.DELETE("/providers/:id", s.deleteProvider)

	admin.PUT("/runners/:id", s.updateRunner)
	admin.GET("/runners/install", s.getRunnerInstall)
	admin.POST("/runners/:id/install", s.installRunner)
	admin.GET("/runners/sign-in", s.getRunnerSignIn)
	admin.POST("/runners/:id/sign-in", s.signInRunner)
	admin.POST("/runners/:id/sign-in/code", s.pasteSignInCode)
	admin.DELETE("/runners/:id/sign-in", s.cancelSignIn)
	admin.POST("/runners/:id/sign-out", s.signOutRunner)
	admin.PUT("/access", s.updateAccess)

	admin.PUT("/secrets/:name", s.saveSecret)
	admin.DELETE("/secrets/:name", s.deleteSecret)

	admin.POST("/repositories", s.addRepository)
	admin.PUT("/repositories/:name", s.updateRepository)
	admin.DELETE("/repositories/:name", s.deleteRepository)

	admin.POST("/integrations", s.addIntegration)
	admin.POST("/integrations/test", s.testIntegration)
	admin.PUT("/integrations/:id", s.updateIntegration)
	admin.DELETE("/integrations/:id", s.deleteIntegration)
	admin.POST("/integrations/:id/telegram/link", s.telegramLink)
	admin.GET("/integrations/:id/telegram/chats", s.telegramChats)
	admin.DELETE("/integrations/:id/telegram/chats/:chat", s.unlinkTelegramChat)

	admin.PUT("/company", s.updateCompany)
	admin.PUT("/budget", s.saveBudget)
	admin.PUT("/rules", s.saveRules)
	admin.PUT("/librarian", s.saveLibrarian)
	admin.POST("/librarian/review", s.reviewMemory)
	admin.GET("/data", s.getData)
	admin.POST("/restart", s.restart)
	admin.GET("/update", s.getUpdate)
	admin.PUT("/update", s.saveUpdateCheck)
	admin.POST("/update", s.installUpdate)
	admin.POST("/update/app", s.installAppUpdate)

	admin.PUT("/modules/:id", s.setModule)

	// Owners only.
	owner := in.Group("", atLeast(models.RoleOwner))
	owner.POST("/reset", s.reset)
	// A backup has everything, the key to the stored API keys and tokens
	// with it: only the owner downloads one.
	owner.GET("/backup", s.getBackup)

	// The modules' own APIs, under /api/m/<ID>.
	s.routeModules(in, admin)

	// The files of artifacts' pages, by addresses Swarble signed: no sign-in.
	if host.Artifacts {
		r.GET("/artifact/:token/*path", s.artifactFile)
	}

	// Any other path under /api is an API that doesn't exist; every other
	// path is the web UI's.
	serveUI := uiHandler(ui)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			writeError(c, http.StatusNotFound, "no such API")
			return
		}
		serveUI(c)
	})

	// Changes come only from Swarble's own pages: another site open in the
	// browser can't make them with the cookie of whoever is signed in.
	return http.NewCrossOriginProtection().Handler(r)
}

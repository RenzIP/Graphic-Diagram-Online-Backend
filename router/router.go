package router

import (
	"github.com/gofiber/fiber/v2"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
	_ "github.com/RenzIP/Graphic-Diagram-Online/docs"
	"github.com/RenzIP/Graphic-Diagram-Online/handler"
	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/ws"
	"github.com/gofiber/swagger"
)

type Handlers struct {
	Health            *handler.HealthHandler
	Auth              *handler.AuthHandler
	Workspace         *handler.WorkspaceHandler
	Project           *handler.ProjectHandler
	Document          *handler.DocumentHandler
	Comment           *handler.CommentHandler
	Admin             *handler.AdminHandler
	Hub               *ws.Hub        // WebSocket collaboration hub
	TicketStore       ws.TicketStore // single-use WS ticket store
	WSTicket          *handler.WSTicketHandler
	WSAuthz           ws.Authorizer // resolves workspace membership/role for WS connections
	LoginRateLimit    fiber.Handler
	RegisterRateLimit fiber.Handler
	SessionState      middleware.SessionStateChecker
	AuditLog          fiber.Handler
}

func Setup(app *fiber.App, cfg *config.Config, h Handlers) {
	app.Use(middleware.Recover())
	app.Use(middleware.RequestID())
	app.Use(middleware.Logger())
	app.Use(middleware.SecurityHeaders())
	app.Use(middleware.CORS(cfg.FrontendURL))
	if h.AuditLog != nil {
		app.Use(h.AuditLog)
	}

	api := app.Group("/api")

	// Swagger documentation endpoint — disabled in production.
	if cfg.Env != "production" {
		app.Get("/docs/*", swagger.New(swagger.Config{
			URL: "doc.json", // Relative URL so it resolves correctly behind proxy/GCF path prefixes
		}))
	}

	registerHandlers := []fiber.Handler{}
	if h.RegisterRateLimit != nil {
		registerHandlers = append(registerHandlers, h.RegisterRateLimit)
	}
	registerHandlers = append(registerHandlers, h.Auth.Register)

	loginHandlers := []fiber.Handler{}
	if h.LoginRateLimit != nil {
		loginHandlers = append(loginHandlers, h.LoginRateLimit)
	}
	loginHandlers = append(loginHandlers, h.Auth.Login)

	app.Post("/register", registerHandlers...)
	app.Post("/login", loginHandlers...)

	api.Get("/health", h.Health.Check)
	api.Post("/register", registerHandlers...)
	api.Post("/login", loginHandlers...)
	api.Post("/auth/register", registerHandlers...)
	api.Post("/auth/login", loginHandlers...)

	csrfGuard := middleware.OriginGuard(cfg.FrontendURL + "," + cfg.BackendURL)
	api.Post("/auth/refresh", csrfGuard, h.Auth.Refresh)
	api.Post("/auth/logout", csrfGuard, h.Auth.Logout)
	api.Post("/logout", csrfGuard, h.Auth.Logout)
	app.Post("/logout", csrfGuard, h.Auth.Logout)

	api.Get("/auth/google", h.Auth.GoogleLogin)
	api.Get("/auth/google/callback", h.Auth.GoogleCallback)
	api.Get("/auth/github", h.Auth.GitHubLogin)
	api.Get("/auth/github/callback", h.Auth.GitHubCallback)

	authMiddleware := middleware.Auth(cfg.JWTSecret, h.SessionState)
	protected := api.Group("", authMiddleware)

	protected.Get("/auth/me", h.Auth.Me)
	protected.Put("/auth/profile", h.Auth.UpdateProfile)
	protected.Put("/change-password", h.Auth.ChangePassword)
	protected.Post("/change-password", h.Auth.ChangePassword)

	adminOnly := protected.Group("/admin", middleware.RequireDBAdmin(middleware.NewDBAdminRoleSource(h.Admin.DB())))
	adminOnly.Get("/overview", h.Admin.GetOverview)
	adminOnly.Get("/users", h.Admin.ListUsers)
	adminOnly.Put("/users/:id/role", h.Admin.UpdateUserRole)
	adminOnly.Delete("/users/:id", h.Admin.DeleteUser)
	adminOnly.Get("/workspaces", h.Admin.ListWorkspaces)
	adminOnly.Delete("/workspaces/:id", h.Admin.DeleteWorkspace)
	adminOnly.Get("/documents", h.Admin.ListDocuments)
	adminOnly.Delete("/documents/:id", h.Admin.DeleteDocument)

	protected.Get("/workspaces", h.Workspace.List)
	protected.Post("/workspaces", h.Workspace.Create)
	protected.Put("/workspaces/:id", h.Workspace.Update)
	protected.Delete("/workspaces/:id", h.Workspace.Delete)

	protected.Get("/workspaces/:id/members", h.Workspace.ListMembers)
	protected.Post("/workspaces/:id/members", h.Workspace.AddMember)
	protected.Put("/workspaces/:id/members/:userId", h.Workspace.UpdateMemberRole)
	protected.Delete("/workspaces/:id/members/:userId", h.Workspace.RemoveMember)

	protected.Get("/workspaces/:id/projects", h.Project.ListByWorkspace)
	protected.Post("/projects", h.Project.Create)
	protected.Put("/projects/:id", h.Project.Update)
	protected.Delete("/projects/:id", h.Project.Delete)

	protected.Get("/documents/recent", h.Document.Recent)
	protected.Get("/projects/:id/documents", h.Document.ListByProject)
	protected.Get("/documents/:id", h.Document.GetByID)
	protected.Post("/documents", h.Document.Create)
	protected.Put("/documents/:id", h.Document.Update)
	protected.Delete("/documents/:id", h.Document.Delete)
	protected.Get("/documents/:id/versions", h.Document.ListVersions)
	protected.Post("/documents/:id/versions/:version/restore", h.Document.RestoreVersion)

	// --- Document discussion room (comments/chat, realtime via WS hub) ---
	if h.Comment != nil {
		protected.Get("/documents/:id/comments", h.Comment.List)
		protected.Get("/documents/:id/comments/members", h.Comment.Members)
		protected.Post("/documents/:id/comments", h.Comment.Create)
		protected.Put("/comments/:id", h.Comment.Update)
		protected.Delete("/comments/:id", h.Comment.Delete)
	}

	// --- WebSocket endpoint for realtime collaboration (one-time ticket) ---
	if h.WSTicket != nil {
		protected.Post("/ws-ticket", h.WSTicket.Issue)
	}
	if h.Hub != nil && h.TicketStore != nil {
		app.Use("/ws", ws.UpgradeMiddleware())
		app.Get("/ws/:documentId", ws.HandleWebSocketTicket(h.Hub, h.TicketStore, h.WSAuthz))
	}
}

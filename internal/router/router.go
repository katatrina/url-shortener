package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/auth"
	"github.com/katatrina/url-shortener/internal/config"
	"github.com/katatrina/url-shortener/internal/link"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/response"
	"github.com/katatrina/url-shortener/internal/router/middleware"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/user"
)

func New(
	cfg *config.Config,
	authHandler *auth.Handler,
	userHandler *user.Handler,
	linkHandler *link.Handler,
	sessionSvc *session.Service,
	limits *ratelimit.Set,
) http.Handler {
	gin.SetMode(gin.ReleaseMode)

	redirect := newRedirectEngine(cfg, linkHandler)
	api := newAPIEngine(cfg, authHandler, userHandler, linkHandler, sessionSvc, limits)

	mux := http.NewServeMux()
	mux.Handle(cfg.RedirectHost+"/", redirect)
	mux.Handle("/", api)

	return normalizeHost(mux)
}

func newEngine(cfg *config.Config) *gin.Engine {
	r := gin.New()
	r.TrustedPlatform = cfg.TrustedPlatform

	return r
}

func newRedirectEngine(cfg *config.Config, linkHandler *link.Handler) *gin.Engine {
	r := newEngine(cfg)
	r.Use(middleware.Recovery(linkHandler.ServerErrorPage))

	r.GET("/", linkHandler.RedirectToFrontend)
	r.HEAD("/", linkHandler.RedirectToFrontend)

	r.GET("/:slug", linkHandler.Redirect)
	r.HEAD("/:slug", linkHandler.Redirect)

	r.NoRoute(linkHandler.NotFoundPage)

	return r
}

func newAPIEngine(
	cfg *config.Config,
	authHandler *auth.Handler,
	userHandler *user.Handler,
	linkHandler *link.Handler,
	sessionSvc *session.Service,
	limits *ratelimit.Set,
) *gin.Engine {
	r := newEngine(cfg)
	r.RedirectTrailingSlash = false

	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLog())
	r.Use(middleware.CORS(cfg.AllowedOrigins...))
	r.Use(middleware.Recovery(response.Internal))
	// After CORS so a 429 still carries CORS headers.
	r.Use(middleware.RateLimit(limits.RequestPerIP, middleware.ByIP))

	authGroup := r.Group("/auth")
	{
		signupCodeLimit := middleware.RateLimit(limits.SendSignupCodePerIP, middleware.ByIP)
		authGroup.POST("/signup/code", signupCodeLimit, wrap(authHandler.SendSignupCode))
		authGroup.POST("/signup/code/resend", signupCodeLimit, wrap(authHandler.ResendSignupCode))
		authGroup.POST("/signup", middleware.RateLimit(limits.SignupPerIP, middleware.ByIP), wrap(authHandler.Signup))
		authGroup.POST("/login", middleware.RateLimit(limits.LoginPerIP, middleware.ByIP), wrap(authHandler.Login))
		authGroup.GET("/google", wrap(authHandler.GoogleLogin))
		authGroup.GET("/google/callback", wrap(authHandler.GoogleCallback))
		authGroup.POST("/logout", wrap(authHandler.Logout))
	}

	requireAuth := middleware.Auth(sessionSvc)
	userLimit := middleware.RateLimit(limits.RequestPerUser, middleware.ByUserID)
	linkWriteLimit := middleware.RateLimit(limits.LinkWritePerUser, middleware.ByUserID)

	r.GET("/me", requireAuth, userLimit, wrap(userHandler.GetMe))

	links := r.Group("/links")
	links.Use(requireAuth, userLimit)
	{
		links.POST("", linkWriteLimit, wrap(linkHandler.CreateLink))
		links.GET("", wrap(linkHandler.ListLinks))
		links.GET("/:id", wrap(linkHandler.GetLink))
		links.GET("/:id/stats", wrap(linkHandler.GetLinkStats))
		links.PATCH("/:id", linkWriteLimit, wrap(linkHandler.UpdateLink))
		links.DELETE("/:id", linkWriteLimit, wrap(linkHandler.DeleteLink))
	}

	// A wrong method on a known path also lands here (no 405).
	r.NoRoute(response.RouteNotFound)

	return r
}

func normalizeHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = strings.ToLower(r.Host)
		next.ServeHTTP(w, r)
	})
}

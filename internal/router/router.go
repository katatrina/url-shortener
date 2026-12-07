package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/auth"
	"github.com/katatrina/url-shortener/internal/config"
	"github.com/katatrina/url-shortener/internal/link"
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
) http.Handler {
	gin.SetMode(gin.ReleaseMode)

	redirect := newRedirectEngine(cfg, linkHandler)
	api := newAPIEngine(cfg, authHandler, userHandler, linkHandler, sessionSvc)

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

	r.GET("/", linkHandler.RedirectToApp)
	r.GET("/:slug", linkHandler.Redirect)
	r.NoRoute(linkHandler.NotFoundPage)

	return r
}

func newAPIEngine(
	cfg *config.Config,
	authHandler *auth.Handler,
	userHandler *user.Handler,
	linkHandler *link.Handler,
	sessionSvc *session.Service,
) *gin.Engine {
	r := newEngine(cfg)
	r.RedirectTrailingSlash = false

	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLog())
	r.Use(middleware.CORS(cfg.AllowedOrigins...))
	r.Use(middleware.Recovery(response.Internal))

	authGroup := r.Group("/auth")
	{
		authGroup.POST("/signup", wrap(authHandler.Signup))
		authGroup.POST("/login", wrap(authHandler.Login))
		authGroup.POST("/logout", wrap(authHandler.Logout))
	}

	requireAuth := middleware.Auth(sessionSvc)

	r.GET("/me", requireAuth, wrap(userHandler.GetMe))

	links := r.Group("/links")
	links.Use(requireAuth)
	{
		links.POST("", wrap(linkHandler.CreateLink))
		links.GET("", wrap(linkHandler.ListLinks))
		links.GET("/:id", wrap(linkHandler.GetLink))
		links.GET("/:id/stats", wrap(linkHandler.GetLinkStats))
		links.PATCH("/:id", wrap(linkHandler.UpdateLink))
		links.DELETE("/:id", wrap(linkHandler.DeleteLink))
	}

	return r
}

func normalizeHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = strings.ToLower(r.Host)
		next.ServeHTTP(w, r)
	})
}

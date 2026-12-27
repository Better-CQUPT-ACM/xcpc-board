package router

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
	"xcpc-board/internal/controller"
	"xcpc-board/internal/middleware"
	"xcpc-board/internal/service"
)

func New(ui fs.FS, boards *service.Manager, auth *middleware.Auth) *gin.Engine {
	r := gin.New()
	r.RedirectTrailingSlash = false
	r.HandleMethodNotAllowed = true
	_ = r.SetTrustedProxies(nil)
	r.Use(middleware.Security, gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "服务内部错误"})
	}))
	h := controller.Controller{Boards: boards, UI: ui, Active: auth.Active}
	read := []string{http.MethodGet, http.MethodHead}
	for _, path := range []string{
		"/", "/board/:id", "/admin", "/admin/",
		"/admin/events/:id", "/admin/events/:id/monitor", "/admin/events/:id/roster",
	} {
		r.Match(read, path, h.Page)
	}
	r.Match(read, "/mark.svg", h.Mark)
	r.Match(read, "/assets/:name", h.Asset)
	r.Match(read, "/xcpcio/*path", h.BoardAsset)
	r.Match(read, "/api/boards", h.Board)
	r.GET("/api/boards/stream", controller.BoardStream(boards.Public))
	r.Match(read, "/api/boards/:id", h.Board)
	r.Match(read, "/api/boards/:id/xcpcio", h.XCPCIO)
	r.GET("/api/boards/:id/xcpcio/stream", controller.BoardStream(boards.XCPCIO))
	r.GET("/api/boards/:id/stream", controller.BoardStream(boards.Public))

	admin := r.Group("/api/admin", middleware.AdminRequests())
	admin.POST("/login", auth.Login)
	admin.Use(auth.Require)
	admin.GET("/session", auth.Session)
	admin.GET("/stream", h.AdminStream)
	admin.POST("/logout", auth.Logout)
	admin.GET("/roster-template", h.Template)
	events := admin.Group("/events")
	events.GET("", h.List)
	events.POST("", h.Save)
	events.GET("/:id", h.Detail)
	events.PUT("/:id", h.Save)
	events.DELETE("/:id", h.Delete)
	events.POST("/:id/sync", h.Sync)
	events.POST("/:id/roster/preview", h.Roster)
	events.PUT("/:id/roster", h.Roster)
	events.DELETE("/:id/roster", h.Roster)
	return r
}

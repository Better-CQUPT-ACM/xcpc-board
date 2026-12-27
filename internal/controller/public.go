package controller

import (
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"xcpc-board/internal/service"
)

type Controller struct {
	Boards *service.Manager
	UI     fs.FS
	Active func(*gin.Context) bool
}

func (h Controller) Board(c *gin.Context) {
	s, err := h.Boards.Public(c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	c.Header("X-Poll-Seconds", strconv.Itoa(s.PollSeconds))
	c.Header("X-Starts-In", strconv.FormatInt(s.StartsIn, 10))
	sendSnapshot(c, s)
}

func (h Controller) XCPCIO(c *gin.Context) {
	s, err := h.Boards.XCPCIO(c.Param("id"))
	if err != nil {
		failure(c, err)
		return
	}
	sendSnapshot(c, s)
}

func sendSnapshot(c *gin.Context, s service.Snapshot) {
	// Explicit zero also replaces a cached "1" on a final 304 response.
	stream := "0"
	if s.Stream {
		stream = "1"
	}
	c.Header("X-Board-Stream", stream)
	if s.Body == nil {
		if !s.Stale || s.PollSeconds > 0 {
			c.Header("Retry-After", "5")
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "榜单暂未同步"})
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Board-Updated", strconv.FormatInt(s.Updated, 10))
	state := "ok"
	if s.Stale {
		state = "stale"
	}
	c.Header("X-Board-Status", state)
	c.Header("ETag", s.ETag)
	if c.GetHeader("If-None-Match") == s.ETag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", s.Body)
}

func (h Controller) Page(c *gin.Context) {
	page := "index.html"
	if c.FullPath() == "/board/:id" {
		if _, err := h.Boards.XCPCIO(c.Param("id")); err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		page = "board.html"
	}
	c.Header("Cache-Control", "no-cache")
	http.ServeFileFS(c.Writer, c.Request, h.UI, page)
}

func (h Controller) BoardAsset(c *gin.Context) {
	path := "xcpcio" + c.Param("path")
	if !fs.ValidPath(path) || strings.Contains(path, `\`) || strings.Contains(path, "/.") {
		c.Status(http.StatusNotFound)
		return
	}
	info, err := fs.Stat(h.UI, path)
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "no-cache")
	http.ServeFileFS(c.Writer, c.Request, h.UI, path)
}

func (h Controller) Mark(c *gin.Context) {
	http.ServeFileFS(c.Writer, c.Request, h.UI, "mark.svg")
}

func (h Controller) Asset(c *gin.Context) {
	name := c.Param("name")
	if !fs.ValidPath(name) || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(c.Writer, c.Request, h.UI, "assets/"+name)
}

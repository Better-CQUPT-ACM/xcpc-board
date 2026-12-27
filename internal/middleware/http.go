package middleware

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"xcpc-board/internal/roster"
)

func Security(c *gin.Context) {
	policy := "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; object-src 'none'"
	if c.FullPath() == "/board/:id" {
		policy += "; img-src 'self' data: blob:; font-src 'self' data:"
	}
	c.Header("Content-Security-Policy", policy)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func AdminRequests() gin.HandlerFunc {
	origins := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		if origins.Check(c.Request) != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请从本站提交操作"})
			return
		}
		var limit int64 = 16 << 10
		if c.ContentType() == "multipart/form-data" {
			limit = roster.MaxBytes + (64 << 10)
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

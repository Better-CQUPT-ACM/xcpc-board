package middleware

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	authCookie  = "board_admin"
	sessionKey  = "board.admin.session"
	sessionTTL  = 12 * time.Hour
	maxSessions = 8
	maxFailures = 5
	maxSources  = 1024
)

type adminSession struct {
	id, csrf string
	expires  time.Time
}

type failures struct {
	count int
	until time.Time
}

// Auth is local to this process and independent of the Hydro account.
type Auth struct {
	username string
	password [sha256.Size]byte
	enabled  bool
	secure   bool

	mu       sync.Mutex
	sessions []adminSession // oldest first
	failed   map[string]failures
}

func NewAuth(username, password string, secure bool) *Auth {
	return &Auth{
		username: username, password: sha256.Sum256([]byte(password)),
		enabled: password != "", secure: secure, failed: make(map[string]failures),
	}
}

func (a *Auth) Login(c *gin.Context) {
	if !a.enabled {
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "请在本机配置 BOARD_ADMIN_PASSWORD 后重启服务"})
		return
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&input) != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请提交用户名和密码"})
		return
	}
	prev, _ := c.Cookie(authCookie)
	s, status := a.authenticate(c.ClientIP(), input.Username, input.Password, prev)
	switch status {
	case http.StatusTooManyRequests:
		c.Header("Retry-After", "60")
		c.AbortWithStatusJSON(status, gin.H{"error": "登录尝试过多，请稍后重试"})
	case http.StatusOK:
		a.cookie(c, s.id)
		c.Set(sessionKey, s)
		a.Session(c)
	default:
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码不正确"})
	}
}

func (a *Auth) authenticate(ip, username, password, prev string) (adminSession, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for addr, f := range a.failed {
		if !now.Before(f.until) {
			delete(a.failed, addr)
		}
	}
	f := a.failed[ip]
	if f.count >= maxFailures || (f.count == 0 && len(a.failed) >= maxSources) {
		return adminSession{}, http.StatusTooManyRequests
	}
	// Compare both credentials at fixed length even when the username is wrong.
	u, want := sha256.Sum256([]byte(username)), sha256.Sum256([]byte(a.username))
	p := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(u[:], want[:])&subtle.ConstantTimeCompare(p[:], a.password[:]) != 1 {
		a.failed[ip] = failures{f.count + 1, now.Add(time.Minute)}
		return adminSession{}, http.StatusUnauthorized
	}
	delete(a.failed, ip)
	a.sessions = slices.DeleteFunc(a.sessions, func(s adminSession) bool {
		return s.id == prev || !now.Before(s.expires)
	})
	if len(a.sessions) >= maxSessions {
		a.sessions = slices.Delete(a.sessions, 0, 1)
	}
	s := adminSession{id: rand.Text(), csrf: rand.Text(), expires: now.Add(sessionTTL)}
	a.sessions = append(a.sessions, s)
	return s, http.StatusOK
}

func (a *Auth) cookie(c *gin.Context, id string) {
	age := int(sessionTTL.Seconds())
	if id == "" {
		age = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: authCookie, Value: id, Path: "/api/admin", MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: a.secure || c.Request.TLS != nil,
	})
}

func (a *Auth) lookup(id string) (adminSession, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.sessions {
		if subtle.ConstantTimeCompare([]byte(s.id), []byte(id)) == 1 && time.Now().Before(s.expires) {
			return s, true
		}
	}
	return adminSession{}, false
}

// Recheck a long-lived stream after revocation, eviction or expiry.
func (a *Auth) Active(c *gin.Context) bool {
	s := c.MustGet(sessionKey).(adminSession)
	_, ok := a.lookup(s.id)
	return ok
}

func (a *Auth) Require(c *gin.Context) {
	id, _ := c.Cookie(authCookie)
	s, ok := a.lookup(id)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录管理后台"})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead &&
		subtle.ConstantTimeCompare([]byte(s.csrf), []byte(c.GetHeader("X-CSRF-Token"))) != 1 {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请求校验失败，请刷新页面后重试"})
		return
	}
	c.Set(sessionKey, s)
	c.Next()
}

func (a *Auth) Session(c *gin.Context) {
	s := c.MustGet(sessionKey).(adminSession)
	c.JSON(http.StatusOK, gin.H{"username": a.username, "csrf": s.csrf})
}

func (a *Auth) Logout(c *gin.Context) {
	s := c.MustGet(sessionKey).(adminSession)
	a.mu.Lock()
	a.sessions = slices.DeleteFunc(a.sessions, func(item adminSession) bool { return item.id == s.id })
	a.mu.Unlock()
	a.cookie(c, "")
	c.Status(http.StatusNoContent)
}

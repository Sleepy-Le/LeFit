package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/auth/dto"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/terms"
)

const RefreshCookieName = "lefit_refresh"
const refreshCookiePath = "/api/v1/auth"

type Handler struct {
	svc          *service.Service
	guard        *protection
	refreshTTL   time.Duration
	cookieSecure bool
	cookieDomain string
	cookieSite   http.SameSite
}

func New(
	svc *service.Service,
	refreshTTL time.Duration,
	cookieSecure bool,
	cookieDomain string,
	cookieSite ...http.SameSite,
) *Handler {
	site := http.SameSiteLaxMode
	if len(cookieSite) > 0 {
		site = cookieSite[0]
	}
	return &Handler{
		svc:          svc,
		refreshTTL:   refreshTTL,
		cookieSecure: cookieSecure,
		cookieDomain: cookieDomain,
		cookieSite:   site,
	}
}

func (h *Handler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if !bindAuth(c, &req) {
		return
	}
	if err := terms.Current().Check(req.Confirmations); err != nil {
		c.Error(err)
		return
	}
	release := h.admit(c, "")
	if release == nil {
		return
	}
	defer release()
	user, err := h.svc.Register(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"user": user})
}

func (h *Handler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req dto.LoginRequest
	if !bindAuth(c, &req) {
		return
	}
	release := h.admit(c, req.UsernameOrEmail)
	if release == nil {
		return
	}
	defer release()
	result, err := h.svc.Login(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	h.setRefreshCookie(c, result.RefreshToken)
	response.OK(c, gin.H{
		"user":         result.User,
		"access_token": result.AccessToken,
		"expires_in":   result.ExpiresIn,
	})
}

func (h *Handler) Refresh(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	raw, err := c.Cookie(RefreshCookieName)
	if err != nil {
		c.Error(apperr.ErrRefreshInvalid)
		return
	}
	result, err := h.svc.Refresh(c.Request.Context(), raw)
	if err != nil {
		h.clearRefreshCookie(c)
		c.Error(err)
		return
	}
	h.setRefreshCookie(c, result.RefreshToken)
	response.OK(c, gin.H{
		"user":         result.User,
		"access_token": result.AccessToken,
		"expires_in":   result.ExpiresIn,
	})
}

func (h *Handler) Logout(c *gin.Context) {
	c.Header("Clear-Site-Data", `"cache"`)
	c.Header("Cache-Control", "no-store")
	raw, _ := c.Cookie(RefreshCookieName)
	if err := h.svc.Logout(c.Request.Context(), raw); err != nil {
		c.Error(err)
		return
	}
	h.clearRefreshCookie(c)
	response.OK(c, nil)
}

func (h *Handler) setRefreshCookie(c *gin.Context, value string) {
	c.SetSameSite(h.cookieSite)
	c.SetCookie(RefreshCookieName, value, int(h.refreshTTL/time.Second), refreshCookiePath, h.cookieDomain, h.cookieSecure, true)
}

func (h *Handler) ClearSessionCookie(c *gin.Context) { h.clearRefreshCookie(c) }

func (h *Handler) clearRefreshCookie(c *gin.Context) {
	c.SetSameSite(h.cookieSite)
	c.SetCookie(RefreshCookieName, "", -1, refreshCookiePath, h.cookieDomain, h.cookieSecure, true)
}

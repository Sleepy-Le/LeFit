package auth

import (
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/terms"
)

type record struct {
	Number string `json:"number"`
	URL    string `json:"url"`
	Icon   string `json:"icon"`
}
type publicSite struct {
	Feedback string         `json:"feedback,omitempty"`
	Operator string         `json:"operator"`
	Email    string         `json:"email"`
	ICP      string         `json:"icp"`
	Versions terms.Versions `json:"versions"`
	Security *record        `json:"public_security_record,omitempty"`
}

var (
	operatorPattern = regexp.MustCompile(`^[\p{Han}A-Za-z0-9 ·（）()_-]{1,80}$`)
	emailPattern    = regexp.MustCompile(`^[A-Za-z0-9._+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	icpPattern      = regexp.MustCompile(`^[\p{Han}]{1,3}ICP备[0-9]{6,12}号(-[0-9]+)?$`)
	securityPattern = regexp.MustCompile(`^[\p{Han}]{1,3}公网安备 *([0-9]{14}) *号$`)
)

func siteData(cfg config.SiteConfig, log *slog.Logger) publicSite {
	field := func(key, value string, valid bool) string {
		if valid {
			return value
		}
		log.Warn("公开字段缺失或格式错误，已隐藏", "field", "LEFIT_SITE_"+key)
		return ""
	}
	s := publicSite{
		Operator: field("OPERATOR", cfg.Operator, operatorPattern.MatchString(cfg.Operator) && strings.TrimSpace(cfg.Operator) != ""),
		Email:    field("EMAIL", cfg.Email, emailPattern.MatchString(cfg.Email) && len(cfg.Email) <= 254),
		ICP:      field("ICP", cfg.ICP, icpPattern.MatchString(cfg.ICP)),
		Versions: terms.Current(), Feedback: strings.TrimSpace(os.Getenv("LEFIT_SITE_FEEDBACK")),
	}
	if cfg.SecurityNumber != "" || cfg.SecurityURL != "" || cfg.SecurityIcon != "" {
		match := securityPattern.FindStringSubmatch(cfg.SecurityNumber)
		n := field("SECURITY_NUMBER", cfg.SecurityNumber, match != nil)
		url := field("SECURITY_URL", cfg.SecurityURL, match != nil && cfg.SecurityURL == "https://beian.mps.gov.cn/#/query/webSearch?code="+match[1])
		icon := field("SECURITY_ICON", cfg.SecurityIcon, cfg.SecurityIcon == "/record.png")
		if n != "" && url != "" && icon != "" {
			s.Security = &record{n, url, icon}
		}
	}
	return s
}

func RegisterPublicSite(r gin.IRouter, cfg config.SiteConfig, log *slog.Logger) {
	site := siteData(cfg, log)
	r.GET("/api/v1/public/site", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		response.OK(c, site)
	})
}

// Register after Auth and before the USER business routes.
func RegisterConfirmations(r *gin.RouterGroup, db *gorm.DB) {
	r.POST("/users/me/confirmations", middleware.RequireRole("USER"), func(c *gin.Context) {
		var req struct {
			Confirmations terms.Versions `json:"confirmations"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.Error(validate.InvalidInput(err))
			return
		}
		id := c.GetUint64(middleware.ContextUserIDKey)
		tx := db.WithContext(c.Request.Context())
		pending, err := terms.Pending(tx, id)
		if err != nil {
			c.Error(err)
			return
		}
		if err = pending.Check(req.Confirmations); err != nil {
			c.Error(err)
			return
		}
		if err = terms.Save(tx, id, pending); err != nil {
			c.Error(err)
			return
		}
		response.OK(c, gin.H{"pending_confirmations": terms.Versions{}})
	})
	r.Use(func(c *gin.Context) {
		if c.GetString(middleware.ContextUserRoleKey) != "USER" || c.Request.Method == "DELETE" {
			return
		}
		pending, err := terms.Pending(db.WithContext(c.Request.Context()), c.GetUint64(middleware.ContextUserIDKey))
		if err != nil {
			c.Error(err)
			c.Abort()
			return
		}
		if len(pending) > 0 {
			// Memory revocation and deletion use a POST command, not DELETE.
			if c.FullPath() == "/api/v1/memories" || c.FullPath() == "/api/v1/privacy" || c.FullPath() == "/api/v1/privacy/history" {
				c.Set(terms.RightsOnly, true)
				return
			}
			c.Error(apperr.ErrTermsChanged)
			c.Abort()
		}
	})
}

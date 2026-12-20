package middleware

import (
	"crypto/subtle"
	"net"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
)

func InternalAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		provided := c.GetHeader("X-Internal-Key")
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
			c.Error(apperr.ErrForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

func InternalSource(allowedCIDRs []string) gin.HandlerFunc {
	networks := make([]*net.IPNet, 0, len(allowedCIDRs))
	for _, cidr := range allowedCIDRs {
		_, network, err := net.ParseCIDR(cidr)
		if err == nil {
			networks = append(networks, network)
		}
	}
	return func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			c.Error(apperr.ErrForbidden)
			c.Abort()
			return
		}
		ip := net.ParseIP(host)
		if ip == nil {
			c.Error(apperr.ErrForbidden)
			c.Abort()
			return
		}
		for _, network := range networks {
			if network.Contains(ip) {
				c.Next()
				return
			}
		}
		c.Error(apperr.ErrForbidden)
		c.Abort()
	}
}

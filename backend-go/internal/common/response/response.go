package response

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
)

type Body struct {
	Code      int    `json:"code"`
	ErrorKey  string `json:"error_key"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{
		Code:      0,
		ErrorKey:  "",
		Message:   "",
		Data:      data,
		RequestID: RequestID(c),
	})
}

func Fail(c *gin.Context, err *apperr.Error) {
	var data any
	if len(err.Fields) > 0 {
		data = gin.H{"fields": err.Fields}
	}
	if err.RetryAfter > 0 {
		seconds := int(math.Ceil(err.RetryAfter.Seconds()))
		if seconds < 1 {
			seconds = 1
		}
		c.Header("Retry-After", strconv.Itoa(seconds))
	}
	c.AbortWithStatusJSON(err.HTTPStatus, Body{
		Code:      err.Code,
		ErrorKey:  err.Key,
		Message:   err.Message,
		Data:      data,
		RequestID: RequestID(c),
	})
}

func RequestID(c *gin.Context) string {
	if v, ok := c.Get("request_id"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

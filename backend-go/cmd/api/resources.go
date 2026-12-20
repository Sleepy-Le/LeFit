package main

import (
	"time"

	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/ratelimit"
)

func resourceLimits(cfg *config.Config) map[string]ratelimit.Resource {
	r := cfg.RateLimit
	perMinute := func(name string, n, active int) ratelimit.Resource {
		return ratelimit.Resource{Scope: name, User: n, Global: n * r.GlobalMultiplier, Window: time.Minute, ActiveUser: 1, ActiveGlobal: active, Timeout: 75 * time.Second}
	}
	sticker := perMinute("sticker", 12, 6)
	return map[string]ratelimit.Resource{
		"POST /api/v1/rights/actions":             perMinute("rights-action", 10, 3),
		"POST /api/v1/rights/download":            perMinute("rights-download", 6, 2),
		"POST /api/v1/chat/sessions":              perMinute("session", 12, 6),
		"POST /api/v1/chat/sessions/:id/messages": {Scope: "chat", User: r.ChatPerMinute, Global: r.ChatGlobalPerMinute, Window: time.Minute},
		"POST /api/v1/food/recognitions":          perMinute("vision", r.VisionPerMinute, 4),
		"POST /api/v1/food/journal/:date/polish":  perMinute("polish", r.PolishPerMinute, 3),
		"POST /api/v1/files/:id/confirm":          perMinute("confirm", 30, 8),
		"POST /api/v1/food/stickers":              sticker,
		"POST /api/v1/food/stickers/:id/retry":    sticker,
		"POST /api/v1/workouts/:id/actions":       {Scope: "workout", User: 90, Global: 90 * r.GlobalMultiplier, Window: time.Minute},
	}
}

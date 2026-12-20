package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testSecret = "01234567890123456789012345678901"

func writeTestConfig(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `server:
  mode: "debug"
database:
  dsn: "test-dsn"
auth:
  jwt_secret: "01234567890123456789012345678901"
ai:
  internal_secret: "01234567890123456789012345678901"
  base_url: "http://127.0.0.1:8090"
internal:
  addr: "127.0.0.1:8081"
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	t.Setenv("CONFIG_PATH", path)
	t.Setenv("LEFIT_DATABASE_DSN", "test-dsn")
	t.Setenv("LEFIT_AUTH_JWT_SECRET", testSecret)
	t.Setenv("LEFIT_AI_INTERNAL_SECRET", testSecret)
}

func setValidOSSEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LEFIT_OSS_ENDPOINT", "https://oss-cn-hangzhou-internal.aliyuncs.com")
	t.Setenv("LEFIT_OSS_REGION", "cn-hangzhou")
	t.Setenv("LEFIT_OSS_BUCKET", "lefit-private-test")
	t.Setenv("LEFIT_OSS_STS_ROLE_ARN", "acs:ram::1234567890:role/lefit-upload")
	t.Setenv("LEFIT_OSS_ACCESS_KEY_ID", "test-access-key-id")
	t.Setenv("LEFIT_OSS_ACCESS_KEY_SECRET", "test-access-key-secret")
}

func TestLoadRequiresOSSSettings(t *testing.T) {
	writeTestConfig(t)
	t.Setenv("LEFIT_OSS_ENDPOINT", "")
	t.Setenv("LEFIT_OSS_REGION", "")
	t.Setenv("LEFIT_OSS_BUCKET", "")
	t.Setenv("LEFIT_OSS_STS_ROLE_ARN", "")
	t.Setenv("LEFIT_OSS_ACCESS_KEY_ID", "")
	t.Setenv("LEFIT_OSS_ACCESS_KEY_SECRET", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "oss.endpoint") {
		t.Fatalf("expected oss.endpoint error, got %v", err)
	}
}

func TestLoadRequiresSTSRole(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_OSS_STS_ROLE_ARN", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "oss.sts_role_arn") {
		t.Fatalf("expected oss.sts_role_arn error, got %v", err)
	}
}

func TestLoadRejectsRAMUserARN(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_OSS_STS_ROLE_ARN", "acs:ram::1234567890:user/lefit")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "oss.sts_role_arn") {
		t.Fatalf("expected oss.sts_role_arn error, got %v", err)
	}
}

func TestLoadRequiresRAMCredentials(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_OSS_ACCESS_KEY_SECRET", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "oss.access_key_secret") {
		t.Fatalf("expected oss.access_key_secret error, got %v", err)
	}
}

func TestLoadRejectsPresignTTLOver15Minutes(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_OSS_PRESIGN_TTL", "16m")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "oss.presign_ttl") {
		t.Fatalf("expected oss.presign_ttl error, got %v", err)
	}
}

func TestProductionIsolation(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_SERVER_ENV", "prod")
	t.Setenv("LEFIT_AUTH_COOKIE_SECURE", "true")
	t.Setenv("LEFIT_SERVER_ALLOWED_ORIGINS", "http://localhost")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "distinct") {
		t.Fatal("reused secret accepted")
	}
	t.Setenv("LEFIT_AI_INTERNAL_SECRET", strings.Repeat("i", 32))
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatal("plain HTTP origin accepted")
	}
	t.Setenv("LEFIT_SERVER_ALLOWED_ORIGINS", "https://site.example.invalid")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}
func TestLoadRequiresSecureCookieInProd(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_SERVER_ENV", "prod")
	t.Setenv("LEFIT_AUTH_COOKIE_SECURE", "false")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "cookie_secure") {
		t.Fatalf("expected cookie_secure error, got %v", err)
	}
}

func TestLoadReadsDeploymentListsFromEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `server:
  addr: ":8080"
  mode: "debug"
  allowed_origins: ["http://localhost:5173"]
  trusted_proxies: ["127.0.0.1"]
database:
  dsn: "test-dsn"
auth:
  jwt_secret: "01234567890123456789012345678901"
ai:
  internal_secret: "01234567890123456789012345678901"
  base_url: "http://127.0.0.1:8090"
internal:
  addr: "127.0.0.1:8081"
  allowed_cidrs: ["127.0.0.1/32"]
knowledge:
  worker_enabled: true
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	t.Setenv("CONFIG_PATH", path)
	t.Setenv("LEFIT_DATABASE_DSN", "test-dsn")
	t.Setenv("LEFIT_AUTH_JWT_SECRET", testSecret)
	t.Setenv("LEFIT_AI_INTERNAL_SECRET", testSecret)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_SERVER_ADDR", ":9090")
	t.Setenv("LEFIT_INTERNAL_ADDR", ":8081")
	t.Setenv("LEFIT_SERVER_ALLOWED_ORIGINS", "https://lefit.example.com")
	t.Setenv("LEFIT_SERVER_TRUSTED_PROXIES", "172.28.0.0/16")
	t.Setenv("LEFIT_INTERNAL_ALLOWED_CIDRS", "172.28.0.0/16")
	t.Setenv("LEFIT_KNOWLEDGE_WORKER_ENABLED", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Server.Addr != ":9090" || cfg.Internal.Addr != ":8081" {
		t.Fatalf("listen env not applied: server=%q internal=%q", cfg.Server.Addr, cfg.Internal.Addr)
	}
	if len(cfg.Server.AllowedOrigins) != 1 || cfg.Server.AllowedOrigins[0] != "https://lefit.example.com" {
		t.Fatalf("allowed origins env not applied: %v", cfg.Server.AllowedOrigins)
	}
	if len(cfg.Server.TrustedProxies) != 1 || cfg.Server.TrustedProxies[0] != "172.28.0.0/16" {
		t.Fatalf("trusted proxies env not applied: %v", cfg.Server.TrustedProxies)
	}
	if len(cfg.Internal.AllowedCIDRs) != 1 || cfg.Internal.AllowedCIDRs[0] != "172.28.0.0/16" {
		t.Fatalf("internal cidrs env not applied: %v", cfg.Internal.AllowedCIDRs)
	}
	if cfg.Knowledge.WorkerEnabled {
		t.Fatal("knowledge worker env not applied")
	}
}

func TestValidOrigins(t *testing.T) {
	if validOrigins([]string{"*"}) {
		t.Fatal("wildcard origin must be rejected")
	}
	if validOrigins([]string{"https://example.com/path"}) {
		t.Fatal("origin with path must be rejected")
	}
	if !validOrigins([]string{"https://example.com"}) {
		t.Fatal("exact https origin should be accepted")
	}
}

func TestLoadAppliesStickerConcurrencyDefaults(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Sticker.UserConcurrency != 2 || cfg.Sticker.GlobalConcurrency != 4 {
		t.Fatalf("sticker concurrency = %d/%d, want 2/4", cfg.Sticker.UserConcurrency, cfg.Sticker.GlobalConcurrency)
	}
}

func TestLoadAppliesOSSAndFileDefaults(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_OSS_PRESIGN_TTL", "")
	t.Setenv("LEFIT_FILE_MAX_IMAGE_MB", "")
	t.Setenv("LEFIT_FILE_MAX_DOC_MB", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.OSS.PresignTTL != 15*time.Minute {
		t.Fatalf("presign ttl = %v, want 15m", cfg.OSS.PresignTTL)
	}
	if cfg.File.MaxImageMB != 8 {
		t.Fatalf("max image mb = %d, want 8", cfg.File.MaxImageMB)
	}
	if cfg.File.MaxDocMB != 20 {
		t.Fatalf("max doc mb = %d, want 20", cfg.File.MaxDocMB)
	}
	if cfg.File.MaxImagePixels != 25_000_000 {
		t.Fatalf("max image pixels = %d, want 25000000", cfg.File.MaxImagePixels)
	}
	if cfg.File.PresignLimitPerHour != 30 {
		t.Fatalf("presign limit = %d, want 30", cfg.File.PresignLimitPerHour)
	}
	if cfg.File.DailyQuotaMB != 200 {
		t.Fatalf("daily quota mb = %d, want 200", cfg.File.DailyQuotaMB)
	}
	if cfg.File.SignURLLimitPerHour != 300 {
		t.Fatalf("sign url limit = %d, want 300", cfg.File.SignURLLimitPerHour)
	}
	if cfg.File.PendingExpireAfter != time.Hour {
		t.Fatalf("pending expire after = %v, want 1h", cfg.File.PendingExpireAfter)
	}
	if cfg.File.CleanupInterval != 10*time.Minute {
		t.Fatalf("cleanup interval = %v, want 10m", cfg.File.CleanupInterval)
	}
	if cfg.Server.Env != "dev" {
		t.Fatalf("server env = %q, want dev", cfg.Server.Env)
	}
}

func TestSiteEnvironment(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_SITE_OPERATOR", "测试站点")
	t.Setenv("LEFIT_SITE_SECURITY_URL", "fixture")
	cfg, err := Load()
	if err != nil || cfg.Site.Operator != "测试站点" || cfg.Site.SecurityURL != "fixture" {
		t.Fatal("site env not bound", err)
	}
}

func TestBudgetEnv(t *testing.T) {
	writeTestConfig(t)
	setValidOSSEnv(t)
	t.Setenv("LEFIT_RATE_LIMIT_REGISTER_ATTEMPTS", "7")
	t.Setenv("LEFIT_SERVER_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")
	t.Setenv("LEFIT_RATE_LIMIT_HASH_CONCURRENCY", "3")
	t.Setenv("LEFIT_RATE_LIMIT_LOGIN_WINDOW", "8s")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Server.AllowedOrigins) != 2 || c.RateLimit.RegisterAttempts != 7 || c.RateLimit.HashConcurrency != 3 || c.RateLimit.LoginWindow != 8*time.Second || len(c.Server.TrustedProxies) > 0 {
		t.Fatal("unsafe defaults or ignored environment")
	}
}

package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type SiteConfig struct {
	Operator       string
	Email          string
	ICP            string
	SecurityNumber string `mapstructure:"security_number"`
	SecurityURL    string `mapstructure:"security_url"`
	SecurityIcon   string `mapstructure:"security_icon"`
}

type Config struct {
	Site      SiteConfig
	Server    ServerConfig
	Database  DatabaseConfig
	PG        PGConfig
	Redis     RedisConfig
	Cache     CacheConfig
	Auth      AuthConfig
	Admin     AdminConfig
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
	Knowledge KnowledgeConfig
	Sticker   StickerConfig
	Pose      PoseConfig
	AI        AIConfig
	Internal  InternalConfig
	OSS       OSSConfig
	File      FileConfig
}

type RedisConfig struct {
	URL          string        `mapstructure:"url"`
	DialTimeout  time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	PoolSize     int           `mapstructure:"pool_size"`
}

type RateLimitConfig struct {
	LoginIPAttempts         int `mapstructure:"login_ip_attempts"`
	RegisterGlobalPerMinute int `mapstructure:"register_global_per_minute"`
	LoginGlobalPerMinute    int `mapstructure:"login_global_per_minute"`
	HashPerMinute           int `mapstructure:"hash_per_minute"`
	HashConcurrency         int `mapstructure:"hash_concurrency"`
	ChatGlobalPerMinute     int `mapstructure:"chat_global_per_minute"`
	ChatConcurrency         int `mapstructure:"chat_concurrency"`
	VisionPerMinute         int `mapstructure:"vision_per_minute"`
	PolishPerMinute         int `mapstructure:"polish_per_minute"`
	MemoryPerMinute         int `mapstructure:"memory_per_minute"`
	GlobalMultiplier        int `mapstructure:"global_multiplier"`

	LoginAttempts       int           `mapstructure:"login_attempts"`
	LoginWindow         time.Duration `mapstructure:"login_window"`
	LoginLock           time.Duration `mapstructure:"login_lock"`
	RegisterAttempts    int           `mapstructure:"register_attempts"`
	RegisterWindow      time.Duration `mapstructure:"register_window"`
	ChatPerMinute       int           `mapstructure:"chat_per_minute"`
	PoseEventsPerMinute int           `mapstructure:"pose_events_per_minute"`
	InternalPerMinute   int           `mapstructure:"internal_per_minute"`
	ChatGenerationTTL   time.Duration `mapstructure:"chat_generation_ttl"`
}

type CacheConfig struct {
	EquipmentCategoriesTTL time.Duration `mapstructure:"equipment_categories_ttl"`
	EquipmentListTTL       time.Duration `mapstructure:"equipment_list_ttl"`
	EquipmentDetailTTL     time.Duration `mapstructure:"equipment_detail_ttl"`
	AIContextTTL           time.Duration `mapstructure:"ai_context_ttl"`
}

type ServerConfig struct {
	Addr                  string        `mapstructure:"addr"`
	Mode                  string        `mapstructure:"mode"`
	Env                   string        `mapstructure:"env"`
	AllowedOrigins        []string      `mapstructure:"allowed_origins"`
	TrustedProxies        []string      `mapstructure:"trusted_proxies"`
	SlowRequestThreshold  time.Duration `mapstructure:"slow_request_threshold"`
	SlowSQLThreshold      time.Duration `mapstructure:"slow_sql_threshold"`
	ShutdownTimeout       time.Duration `mapstructure:"shutdown_timeout"`
	DrainTimeout          time.Duration `mapstructure:"drain_timeout"`
	WorkerShutdownTimeout time.Duration `mapstructure:"worker_shutdown_timeout"`
}

type DatabaseConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

type PGConfig struct {
	DSN string `mapstructure:"dsn"`
}

type AuthConfig struct {
	JWTSecret      string        `mapstructure:"jwt_secret"`
	AccessTTL      time.Duration `mapstructure:"access_ttl"`
	RefreshTTL     time.Duration `mapstructure:"refresh_ttl"`
	CookieSecure   bool          `mapstructure:"cookie_secure"`
	CookieDomain   string        `mapstructure:"cookie_domain"`
	CookieSameSite string        `mapstructure:"cookie_same_site"`
	BcryptCost     int           `mapstructure:"bcrypt_cost"`
}

type AdminConfig struct {
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
}

type KnowledgeConfig struct {
	WorkerEnabled   bool          `mapstructure:"worker_enabled"`
	WorkerInterval  time.Duration `mapstructure:"worker_interval"`
	WorkerLease     time.Duration `mapstructure:"worker_lease"`
	WorkerRetryBase time.Duration `mapstructure:"worker_retry_base"`
}

type StickerConfig struct {
	WorkerEnabled      bool          `mapstructure:"worker_enabled"`
	WorkerInterval     time.Duration `mapstructure:"worker_interval"`
	WorkerLease        time.Duration `mapstructure:"worker_lease"`
	RetryBase          time.Duration `mapstructure:"retry_base"`
	MaxAttempts        int           `mapstructure:"max_attempts"`
	Timeout            time.Duration `mapstructure:"timeout"`
	StyleVersionPixel  string        `mapstructure:"style_version_pixel"`
	StyleVersionCutout string        `mapstructure:"style_version_cutout"`
	DailyLimit         int           `mapstructure:"daily_limit"`
	UserConcurrency    int           `mapstructure:"user_concurrency"`
	GlobalConcurrency  int           `mapstructure:"global_concurrency"`
}

type PoseConfig struct {
	WorkerEnabled  bool          `mapstructure:"worker_enabled"`
	WorkerInterval time.Duration `mapstructure:"worker_interval"`
}

type AIConfig struct {
	BaseURL        string        `mapstructure:"base_url"`
	InternalSecret string        `mapstructure:"internal_secret"`
	Timeout        time.Duration `mapstructure:"timeout"`
	IndexTimeout   time.Duration `mapstructure:"index_timeout"`
}

type InternalConfig struct {
	Addr         string   `mapstructure:"addr"`
	AllowedCIDRs []string `mapstructure:"allowed_cidrs"`
}

type OSSConfig struct {
	Endpoint        string        `mapstructure:"endpoint"`
	PublicEndpoint  string        `mapstructure:"public_endpoint"`
	Region          string        `mapstructure:"region"`
	Bucket          string        `mapstructure:"bucket"`
	STSRoleARN      string        `mapstructure:"sts_role_arn"`
	STSEndpoint     string        `mapstructure:"sts_endpoint"`
	AccessKeyID     string        `mapstructure:"access_key_id"`
	AccessKeySecret string        `mapstructure:"access_key_secret"`
	PresignTTL      time.Duration `mapstructure:"presign_ttl"`
}

type FileConfig struct {
	MaxImageMB          int           `mapstructure:"max_image_mb"`
	MaxDocMB            int           `mapstructure:"max_doc_mb"`
	MaxImagePixels      int           `mapstructure:"max_image_pixels"`
	PresignLimitPerHour int           `mapstructure:"presign_limit_per_hour"`
	GlobalDailyQuotaMB  int           `mapstructure:"global_daily_quota_mb"`
	DailyQuotaMB        int           `mapstructure:"daily_quota_mb"`
	SignURLLimitPerHour int           `mapstructure:"sign_url_limit_per_hour"`
	PendingExpireAfter  time.Duration `mapstructure:"pending_expire_after"`
	CleanupInterval     time.Duration `mapstructure:"cleanup_interval"`
}

func newViper() (*viper.Viper, error) {
	v := viper.New()
	v.SetConfigType("yaml")
	if path := os.Getenv("CONFIG_PATH"); path != "" {
		v.SetConfigFile(path)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath("configs")
		v.AddConfigPath("../configs")
	}
	v.SetEnvPrefix("LEFIT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return nil, fmt.Errorf("read config: %w", err)
		}
	}
	for key, env := range map[string]string{
		"server.allowed_origins":                "LEFIT_SERVER_ALLOWED_ORIGINS",
		"internal.allowed_cidrs":                "LEFIT_INTERNAL_ALLOWED_CIDRS",
		"server.trusted_proxies":                "LEFIT_SERVER_TRUSTED_PROXIES",
		"file.global_daily_quota_mb":            "LEFIT_FILE_GLOBAL_DAILY_QUOTA_MB",
		"rate_limit.login_ip_attempts":          "LEFIT_RATE_LIMIT_LOGIN_IP_ATTEMPTS",
		"rate_limit.register_global_per_minute": "LEFIT_RATE_LIMIT_REGISTER_GLOBAL_PER_MINUTE",
		"rate_limit.login_global_per_minute":    "LEFIT_RATE_LIMIT_LOGIN_GLOBAL_PER_MINUTE",
		"rate_limit.hash_per_minute":            "LEFIT_RATE_LIMIT_HASH_PER_MINUTE",
		"rate_limit.hash_concurrency":           "LEFIT_RATE_LIMIT_HASH_CONCURRENCY",
		"rate_limit.chat_global_per_minute":     "LEFIT_RATE_LIMIT_CHAT_GLOBAL_PER_MINUTE",
		"rate_limit.chat_concurrency":           "LEFIT_RATE_LIMIT_CHAT_CONCURRENCY",
		"rate_limit.vision_per_minute":          "LEFIT_RATE_LIMIT_VISION_PER_MINUTE",
		"rate_limit.polish_per_minute":          "LEFIT_RATE_LIMIT_POLISH_PER_MINUTE",
		"rate_limit.memory_per_minute":          "LEFIT_RATE_LIMIT_MEMORY_PER_MINUTE",
		"rate_limit.global_multiplier":          "LEFIT_RATE_LIMIT_GLOBAL_MULTIPLIER",
		"site.operator":                         "LEFIT_SITE_OPERATOR",
		"site.email":                            "LEFIT_SITE_EMAIL",
		"site.icp":                              "LEFIT_SITE_ICP",
		"site.security_number":                  "LEFIT_SITE_SECURITY_NUMBER",
		"site.security_url":                     "LEFIT_SITE_SECURITY_URL",
		"site.security_icon":                    "LEFIT_SITE_SECURITY_ICON",
		"admin.username":                        "ADMIN_USERNAME",
		"admin.password":                        "ADMIN_PASSWORD",
		"server.env":                            "LEFIT_SERVER_ENV",
		"server.slow_request_threshold":         "LEFIT_SERVER_SLOW_REQUEST_THRESHOLD",
		"server.slow_sql_threshold":             "LEFIT_SERVER_SLOW_SQL_THRESHOLD",
		"server.drain_timeout":                  "LEFIT_SERVER_DRAIN_TIMEOUT",
		"server.worker_shutdown_timeout":        "LEFIT_SERVER_WORKER_SHUTDOWN_TIMEOUT",
		"auth.cookie_secure":                    "LEFIT_AUTH_COOKIE_SECURE",
		"auth.cookie_domain":                    "LEFIT_AUTH_COOKIE_DOMAIN",
		"auth.cookie_same_site":                 "LEFIT_AUTH_COOKIE_SAME_SITE",
		"pg.dsn":                                "LEFIT_PG_DSN",
		"oss.endpoint":                          "LEFIT_OSS_ENDPOINT",
		"oss.public_endpoint":                   "LEFIT_OSS_PUBLIC_ENDPOINT",
		"oss.region":                            "LEFIT_OSS_REGION",
		"oss.bucket":                            "LEFIT_OSS_BUCKET",
		"oss.sts_role_arn":                      "LEFIT_OSS_STS_ROLE_ARN",
		"oss.sts_endpoint":                      "LEFIT_OSS_STS_ENDPOINT",
		"oss.access_key_id":                     "LEFIT_OSS_ACCESS_KEY_ID",
		"oss.access_key_secret":                 "LEFIT_OSS_ACCESS_KEY_SECRET",
		"oss.presign_ttl":                       "LEFIT_OSS_PRESIGN_TTL",
		"file.max_image_mb":                     "LEFIT_FILE_MAX_IMAGE_MB",
		"file.max_doc_mb":                       "LEFIT_FILE_MAX_DOC_MB",
		"file.max_image_pixels":                 "LEFIT_FILE_MAX_IMAGE_PIXELS",
		"file.presign_limit_per_hour":           "LEFIT_FILE_PRESIGN_LIMIT_PER_HOUR",
		"file.daily_quota_mb":                   "LEFIT_FILE_DAILY_QUOTA_MB",
		"file.sign_url_limit_per_hour":          "LEFIT_FILE_SIGN_URL_LIMIT_PER_HOUR",
		"file.pending_expire_after":             "LEFIT_FILE_PENDING_EXPIRE_AFTER",
		"file.cleanup_interval":                 "LEFIT_FILE_CLEANUP_INTERVAL",
		"redis.url":                             "LEFIT_REDIS_URL",
		"redis.dial_timeout":                    "LEFIT_REDIS_DIAL_TIMEOUT",
		"redis.read_timeout":                    "LEFIT_REDIS_READ_TIMEOUT",
		"redis.write_timeout":                   "LEFIT_REDIS_WRITE_TIMEOUT",
		"redis.pool_size":                       "LEFIT_REDIS_POOL_SIZE",
		"rate_limit.login_attempts":             "LEFIT_RATE_LIMIT_LOGIN_ATTEMPTS",
		"rate_limit.login_window":               "LEFIT_RATE_LIMIT_LOGIN_WINDOW",
		"rate_limit.login_lock":                 "LEFIT_RATE_LIMIT_LOGIN_LOCK",
		"rate_limit.register_attempts":          "LEFIT_RATE_LIMIT_REGISTER_ATTEMPTS",
		"rate_limit.register_window":            "LEFIT_RATE_LIMIT_REGISTER_WINDOW",
		"rate_limit.chat_per_minute":            "LEFIT_RATE_LIMIT_CHAT_PER_MINUTE",
		"rate_limit.pose_events_per_minute":     "LEFIT_RATE_LIMIT_POSE_EVENTS_PER_MINUTE",
		"rate_limit.internal_per_minute":        "LEFIT_RATE_LIMIT_INTERNAL_PER_MINUTE",
		"rate_limit.chat_generation_ttl":        "LEFIT_RATE_LIMIT_CHAT_GENERATION_TTL",
		"cache.equipment_categories_ttl":        "LEFIT_CACHE_EQUIPMENT_CATEGORIES_TTL",
		"cache.equipment_list_ttl":              "LEFIT_CACHE_EQUIPMENT_LIST_TTL",
		"cache.equipment_detail_ttl":            "LEFIT_CACHE_EQUIPMENT_DETAIL_TTL",
		"cache.ai_context_ttl":                  "LEFIT_CACHE_AI_CONTEXT_TTL",
	} {
		if err := v.BindEnv(key, env); err != nil {
			return nil, fmt.Errorf("bind env %s: %w", env, err)
		}
	}
	return v, nil
}

func LoadDSN() (string, error) {
	v, err := newViper()
	if err != nil {
		return "", err
	}
	dsn := strings.TrimSpace(v.GetString("database.dsn"))
	if dsn == "" {
		return "", errors.New("database.dsn is required (env LEFIT_DATABASE_DSN)")
	}
	return dsn, nil
}

func Load() (*Config, error) {
	v, err := newViper()
	if err != nil {
		return nil, err
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	cfg.applyDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	if c.Server.Mode == "" {
		c.Server.Mode = "release"
	}
	if c.Server.Env == "" {
		if c.Server.Mode == "release" {
			c.Server.Env = "prod"
		} else {
			c.Server.Env = "dev"
		}
	}
	if c.Server.ShutdownTimeout <= 0 {
		c.Server.ShutdownTimeout = 10 * time.Second
	}
	if c.Server.DrainTimeout <= 0 {
		c.Server.DrainTimeout = 15 * time.Second
	}
	if c.Server.WorkerShutdownTimeout <= 0 {
		c.Server.WorkerShutdownTimeout = 5 * time.Second
	}
	if c.RateLimit.LoginIPAttempts <= 0 {
		c.RateLimit.LoginIPAttempts = 30
	}
	if c.RateLimit.RegisterGlobalPerMinute <= 0 {
		c.RateLimit.RegisterGlobalPerMinute = 30
	}
	if c.RateLimit.LoginGlobalPerMinute <= 0 {
		c.RateLimit.LoginGlobalPerMinute = 120
	}
	if c.RateLimit.HashPerMinute <= 0 {
		c.RateLimit.HashPerMinute = 60
	}
	if c.RateLimit.HashConcurrency <= 0 {
		c.RateLimit.HashConcurrency = 2
	}
	if c.RateLimit.ChatGlobalPerMinute <= 0 {
		c.RateLimit.ChatGlobalPerMinute = 80
	}
	if c.RateLimit.ChatConcurrency <= 0 {
		c.RateLimit.ChatConcurrency = 8
	}
	if c.RateLimit.VisionPerMinute <= 0 {
		c.RateLimit.VisionPerMinute = 6
	}
	if c.RateLimit.PolishPerMinute <= 0 {
		c.RateLimit.PolishPerMinute = 4
	}
	if c.RateLimit.MemoryPerMinute <= 0 {
		c.RateLimit.MemoryPerMinute = 12
	}
	if c.RateLimit.GlobalMultiplier <= 0 {
		c.RateLimit.GlobalMultiplier = 10
	}
	if c.File.GlobalDailyQuotaMB <= 0 {
		c.File.GlobalDailyQuotaMB = 2048
	}
	if c.Server.SlowRequestThreshold <= 0 {
		c.Server.SlowRequestThreshold = 3 * time.Second
	}
	if c.Server.SlowSQLThreshold <= 0 {
		c.Server.SlowSQLThreshold = 500 * time.Millisecond
	}
	if c.Database.MaxOpenConns <= 0 {
		c.Database.MaxOpenConns = 25
	}
	if c.Database.MaxIdleConns <= 0 {
		c.Database.MaxIdleConns = 10
	}
	if c.Database.ConnMaxLifetime <= 0 {
		c.Database.ConnMaxLifetime = 30 * time.Minute
	}
	if c.Redis.URL == "" {
		c.Redis.URL = "redis://127.0.0.1:6379/1"
	}
	if c.Redis.DialTimeout <= 0 {
		c.Redis.DialTimeout = 3 * time.Second
	}
	if c.Redis.ReadTimeout <= 0 {
		c.Redis.ReadTimeout = 3 * time.Second
	}
	if c.Redis.WriteTimeout <= 0 {
		c.Redis.WriteTimeout = 3 * time.Second
	}
	if c.Redis.PoolSize <= 0 {
		c.Redis.PoolSize = 20
	}
	if c.RateLimit.LoginAttempts <= 0 {
		c.RateLimit.LoginAttempts = 5
	}
	if c.RateLimit.LoginWindow <= 0 {
		c.RateLimit.LoginWindow = 5 * time.Minute
	}
	if c.RateLimit.LoginLock <= 0 {
		c.RateLimit.LoginLock = 15 * time.Minute
	}
	if c.RateLimit.RegisterAttempts <= 0 {
		c.RateLimit.RegisterAttempts = 3
	}
	if c.RateLimit.RegisterWindow <= 0 {
		c.RateLimit.RegisterWindow = time.Hour
	}
	if c.RateLimit.ChatPerMinute <= 0 {
		c.RateLimit.ChatPerMinute = 20
	}
	if c.RateLimit.PoseEventsPerMinute <= 0 {
		c.RateLimit.PoseEventsPerMinute = 60
	}
	if c.RateLimit.InternalPerMinute <= 0 {
		c.RateLimit.InternalPerMinute = 600
	}
	if c.RateLimit.ChatGenerationTTL <= 0 {
		c.RateLimit.ChatGenerationTTL = 65 * time.Minute
	}
	if c.Cache.EquipmentCategoriesTTL <= 0 {
		c.Cache.EquipmentCategoriesTTL = 5 * time.Minute
	}
	if c.Cache.EquipmentListTTL <= 0 {
		c.Cache.EquipmentListTTL = 5 * time.Minute
	}
	if c.Cache.EquipmentDetailTTL <= 0 {
		c.Cache.EquipmentDetailTTL = 10 * time.Minute
	}
	if c.Cache.AIContextTTL <= 0 {
		c.Cache.AIContextTTL = time.Minute
	}
	if c.Auth.AccessTTL <= 0 {
		c.Auth.AccessTTL = 15 * time.Minute
	}
	if c.Auth.RefreshTTL <= 0 {
		c.Auth.RefreshTTL = 7 * 24 * time.Hour
	}
	if c.Auth.BcryptCost <= 0 {
		c.Auth.BcryptCost = 12
	}
	if c.Auth.CookieSameSite == "" {
		c.Auth.CookieSameSite = "lax"
	}
	if c.Knowledge.WorkerInterval <= 0 {
		c.Knowledge.WorkerInterval = 2 * time.Second
	}
	if c.Knowledge.WorkerLease <= 0 {
		c.Knowledge.WorkerLease = 5 * time.Minute
	}
	if c.Knowledge.WorkerRetryBase <= 0 {
		c.Knowledge.WorkerRetryBase = 5 * time.Second
	}
	if c.Sticker.WorkerInterval <= 0 {
		c.Sticker.WorkerInterval = 2 * time.Second
	}
	if c.Sticker.WorkerLease <= 0 {
		c.Sticker.WorkerLease = 5 * time.Minute
	}
	if c.Sticker.RetryBase <= 0 {
		c.Sticker.RetryBase = 5 * time.Second
	}
	if c.Sticker.MaxAttempts <= 0 {
		c.Sticker.MaxAttempts = 2
	}
	if c.Sticker.Timeout <= 0 {
		c.Sticker.Timeout = 60 * time.Second
	}
	if strings.TrimSpace(c.Sticker.StyleVersionPixel) == "" {
		c.Sticker.StyleVersionPixel = "u2netp-pixel-v1"
	}
	if strings.TrimSpace(c.Sticker.StyleVersionCutout) == "" {
		c.Sticker.StyleVersionCutout = "u2netp-cutout-v1"
	}
	if c.Sticker.DailyLimit <= 0 {
		c.Sticker.DailyLimit = 100
	}
	if c.Sticker.UserConcurrency <= 0 {
		c.Sticker.UserConcurrency = 2
	}
	if c.Sticker.GlobalConcurrency <= 0 {
		c.Sticker.GlobalConcurrency = 4
	}
	if c.Pose.WorkerInterval <= 0 {
		c.Pose.WorkerInterval = time.Minute
	}
	if c.AI.BaseURL == "" {
		c.AI.BaseURL = "http://127.0.0.1:8090"
	}
	if c.AI.Timeout <= 0 {
		c.AI.Timeout = 60 * time.Second
	}
	if c.AI.IndexTimeout <= 0 {
		c.AI.IndexTimeout = 5 * time.Minute
	}
	if c.Internal.Addr == "" {
		c.Internal.Addr = "127.0.0.1:8081"
	}
	if len(c.Internal.AllowedCIDRs) == 0 {
		c.Internal.AllowedCIDRs = []string{
			"127.0.0.1/32",
			"::1/128",
		}
	}
	if c.OSS.PresignTTL <= 0 {
		c.OSS.PresignTTL = 15 * time.Minute
	}
	if c.File.MaxImageMB <= 0 {
		c.File.MaxImageMB = 8
	}
	if c.File.MaxDocMB <= 0 {
		c.File.MaxDocMB = 20
	}
	if c.File.MaxImagePixels <= 0 {
		c.File.MaxImagePixels = 25_000_000
	}
	if c.File.PresignLimitPerHour <= 0 {
		c.File.PresignLimitPerHour = 30
	}
	if c.File.DailyQuotaMB <= 0 {
		c.File.DailyQuotaMB = 200
	}
	if c.File.SignURLLimitPerHour <= 0 {
		c.File.SignURLLimitPerHour = 300
	}
	if c.File.PendingExpireAfter <= 0 {
		c.File.PendingExpireAfter = time.Hour
	}
	if c.File.CleanupInterval <= 0 {
		c.File.CleanupInterval = 10 * time.Minute
	}
}

func (c *Config) validate() error {
	if strings.TrimSpace(c.Database.DSN) == "" {
		return errors.New("database.dsn is required (env LEFIT_DATABASE_DSN)")
	}
	if len(c.Auth.JWTSecret) < 32 {
		return errors.New("auth.jwt_secret must be at least 32 characters (env LEFIT_AUTH_JWT_SECRET)")
	}
	if c.Auth.AccessTTL <= 0 || c.Auth.RefreshTTL <= 0 {
		return errors.New("auth token TTLs must be positive")
	}
	if c.Auth.BcryptCost < 10 || c.Auth.BcryptCost > 15 {
		return errors.New("auth.bcrypt_cost must be between 10 and 15")
	}
	switch strings.ToLower(c.Auth.CookieSameSite) {
	case "lax", "strict", "none":
	default:
		return errors.New("auth.cookie_same_site must be lax, strict or none")
	}
	if strings.EqualFold(c.Auth.CookieSameSite, "none") && !c.Auth.CookieSecure {
		return errors.New("auth.cookie_same_site=none requires auth.cookie_secure=true")
	}
	if (c.Server.Env == "prod" || c.Server.Env == "production") && !c.Auth.CookieSecure {
		return errors.New("auth.cookie_secure must be true when server.env=prod")
	}
	if c.Server.Env == "prod" || c.Server.Env == "production" {
		if c.Auth.JWTSecret == c.AI.InternalSecret || strings.HasPrefix(c.Auth.JWTSecret, "replace-") || strings.HasPrefix(c.AI.InternalSecret, "replace-") {
			return errors.New("production JWT and internal secrets must be distinct and non-placeholder")
		}
		if len(c.Server.AllowedOrigins) != 1 || !strings.HasPrefix(c.Server.AllowedOrigins[0], "https://") {
			return errors.New("production requires one HTTPS origin")
		}
	}
	if !validOrigins(c.Server.AllowedOrigins) {
		return errors.New("server.allowed_origins must contain exact http(s) origins without paths or wildcards")
	}
	if c.Server.SlowRequestThreshold <= 0 || c.Server.SlowSQLThreshold <= 0 {
		return errors.New("server slow request/SQL thresholds must be positive")
	}
	if c.Server.DrainTimeout <= 0 || c.Server.WorkerShutdownTimeout <= 0 {
		return errors.New("server drain/worker shutdown timeouts must be positive")
	}
	if c.Server.ShutdownTimeout+c.Server.WorkerShutdownTimeout > c.Server.DrainTimeout {
		return errors.New("server.shutdown_timeout + server.worker_shutdown_timeout must not exceed server.drain_timeout")
	}
	if !strings.HasPrefix(c.Redis.URL, "redis://") && !strings.HasPrefix(c.Redis.URL, "rediss://") {
		return errors.New("redis.url must be a redis:// or rediss:// URL")
	}
	if c.Redis.PoolSize <= 0 || c.Redis.DialTimeout <= 0 ||
		c.Redis.ReadTimeout <= 0 || c.Redis.WriteTimeout <= 0 {
		return errors.New("redis timeouts and pool size must be positive")
	}
	r := c.RateLimit
	if r.LoginWindow < time.Second || r.LoginWindow > time.Hour || r.LoginLock < time.Second || r.LoginLock > time.Hour ||
		r.RegisterWindow < time.Second || r.RegisterWindow > 24*time.Hour || r.ChatGenerationTTL < 6*time.Minute {
		return errors.New("rate_limit requires login window and lock 1s..1h, register window 1s..24h, chat generation TTL >=6m")
	}
	if c.Cache.EquipmentCategoriesTTL <= 0 || c.Cache.EquipmentListTTL <= 0 ||
		c.Cache.EquipmentDetailTTL <= 0 || c.Cache.AIContextTTL <= 0 {
		return errors.New("cache TTLs must be positive")
	}
	if c.Sticker.UserConcurrency <= 0 || c.Sticker.GlobalConcurrency <= 0 {
		return errors.New("sticker concurrency limits must be positive")
	}
	if strings.TrimSpace(c.AI.BaseURL) == "" {
		return errors.New("ai.base_url is required")
	}
	if len(c.AI.InternalSecret) < 32 {
		return errors.New("ai.internal_secret must be at least 32 characters (env LEFIT_AI_INTERNAL_SECRET)")
	}
	if c.AI.Timeout <= 0 {
		return errors.New("ai.timeout must be positive")
	}
	if strings.TrimSpace(c.Internal.Addr) == "" {
		return errors.New("internal.addr is required")
	}
	for _, cidr := range c.Internal.AllowedCIDRs {
		if _, _, err := net.ParseCIDR(cidr); err != nil {
			return fmt.Errorf("internal.allowed_cidrs contains invalid CIDR %q", cidr)
		}
	}
	if strings.TrimSpace(c.OSS.Endpoint) == "" {
		return errors.New("oss.endpoint is required (env LEFIT_OSS_ENDPOINT)")
	}
	if strings.TrimSpace(c.OSS.Region) == "" {
		return errors.New("oss.region is required (env LEFIT_OSS_REGION)")
	}
	if strings.TrimSpace(c.OSS.Bucket) == "" {
		return errors.New("oss.bucket is required (env LEFIT_OSS_BUCKET)")
	}
	roleARN := strings.TrimSpace(c.OSS.STSRoleARN)
	if !strings.HasPrefix(roleARN, "acs:ram::") || !strings.Contains(roleARN, ":role/") {
		return errors.New("oss.sts_role_arn must be a RAM role ARN like acs:ram::<account-id>:role/<role-name> (env LEFIT_OSS_STS_ROLE_ARN)")
	}
	if strings.TrimSpace(c.OSS.AccessKeyID) == "" {
		return errors.New("oss.access_key_id is required (env LEFIT_OSS_ACCESS_KEY_ID)")
	}
	if strings.TrimSpace(c.OSS.AccessKeySecret) == "" {
		return errors.New("oss.access_key_secret is required (env LEFIT_OSS_ACCESS_KEY_SECRET)")
	}
	if c.OSS.PresignTTL <= 0 || c.OSS.PresignTTL > 15*time.Minute {
		return errors.New("oss.presign_ttl must be between 1s and 15m")
	}
	if c.File.MaxImageMB <= 0 {
		return errors.New("file.max_image_mb must be positive")
	}
	if c.File.MaxDocMB <= 0 {
		return errors.New("file.max_doc_mb must be positive")
	}
	if c.File.MaxImagePixels <= 0 {
		return errors.New("file.max_image_pixels must be positive")
	}
	if c.File.PresignLimitPerHour <= 0 {
		return errors.New("file.presign_limit_per_hour must be positive")
	}
	if c.File.DailyQuotaMB <= 0 {
		return errors.New("file.daily_quota_mb must be positive")
	}
	if c.File.SignURLLimitPerHour <= 0 {
		return errors.New("file.sign_url_limit_per_hour must be positive")
	}
	if c.File.PendingExpireAfter < 15*time.Minute {
		return errors.New("file.pending_expire_after must be at least 15m")
	}
	if c.File.CleanupInterval <= 0 {
		return errors.New("file.cleanup_interval must be positive")
	}
	if !validEnv(c.Server.Env) {
		return errors.New("server.env must contain only lowercase letters, digits or hyphens")
	}
	return nil
}

func validOrigins(origins []string) bool {
	for _, raw := range origins {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "*") {
			return false
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Host == "" {
			return false
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return false
		}
		if parsed.Path != "" {
			return false
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
			return false
		}
	}
	return true
}

func validEnv(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 16 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

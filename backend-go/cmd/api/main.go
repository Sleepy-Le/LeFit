package main

import (
	"context"
	"errors"
	"fmt"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/rights"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/ai"
	auditrepo "lefit/backend/internal/audit/repository"
	"lefit/backend/internal/auth"
	"lefit/backend/internal/auth/handler"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/chat"
	chathandler "lefit/backend/internal/chat/handler"
	chatlimiter "lefit/backend/internal/chat/limiter"
	chatrepo "lefit/backend/internal/chat/repository"
	chatservice "lefit/backend/internal/chat/service"
	chatstream "lefit/backend/internal/chat/stream"
	"lefit/backend/internal/checkin"
	checkinhandler "lefit/backend/internal/checkin/handler"
	checkinrepo "lefit/backend/internal/checkin/repository"
	checkinservice "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/equipment"
	equipmenthandler "lefit/backend/internal/equipment/handler"
	equipmentrepo "lefit/backend/internal/equipment/repository"
	equipmentservice "lefit/backend/internal/equipment/service"
	"lefit/backend/internal/file"
	filehandler "lefit/backend/internal/file/handler"
	filerepo "lefit/backend/internal/file/repository"
	fileservice "lefit/backend/internal/file/service"
	"lefit/backend/internal/journal"
	"lefit/backend/internal/knowledge"
	knowledgehandler "lefit/backend/internal/knowledge/handler"
	knowledgerepo "lefit/backend/internal/knowledge/repository"
	knowledgeservice "lefit/backend/internal/knowledge/service"
	"lefit/backend/internal/memory"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/plan"
	planhandler "lefit/backend/internal/plan/handler"
	planrepo "lefit/backend/internal/plan/repository"
	planservice "lefit/backend/internal/plan/service"
	"lefit/backend/internal/platform/cache"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/database"
	"lefit/backend/internal/platform/health"
	"lefit/backend/internal/platform/lifecycle"
	"lefit/backend/internal/platform/logging"
	"lefit/backend/internal/platform/ossstore"
	"lefit/backend/internal/platform/ratelimit"
	redisclient "lefit/backend/internal/platform/redis"
	"lefit/backend/internal/pose"
	posehandler "lefit/backend/internal/pose/handler"
	poserepo "lefit/backend/internal/pose/repository"
	poseservice "lefit/backend/internal/pose/service"
	"lefit/backend/internal/profile"
	profiledto "lefit/backend/internal/profile/dto"
	profilehandler "lefit/backend/internal/profile/handler"
	profilerepo "lefit/backend/internal/profile/repository"
	profileservice "lefit/backend/internal/profile/service"
	"lefit/backend/internal/user"
	userhandler "lefit/backend/internal/user/handler"
	userrepo "lefit/backend/internal/user/repository"
	userservice "lefit/backend/internal/user/service"
	"lefit/backend/internal/workout"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "api startup/runtime failure (%T)\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg.Server.Mode)
	slog.SetDefault(log)
	gin.SetMode(cfg.Server.Mode)

	ctx := context.Background()
	drainState := &lifecycle.DrainState{}
	chatTracker := lifecycle.NewTracker()
	knowledgeTracker := lifecycle.NewTracker()
	chatRegistry := chatstream.NewRegistry()
	redisClient, err := redisclient.New(ctx, redisclient.Options{
		URL:          cfg.Redis.URL,
		DialTimeout:  cfg.Redis.DialTimeout,
		ReadTimeout:  cfg.Redis.ReadTimeout,
		WriteTimeout: cfg.Redis.WriteTimeout,
		PoolSize:     cfg.Redis.PoolSize,
	})
	if err != nil {
		return err
	}
	defer func() { _ = redisclient.Close(redisClient) }()
	rateLimiter := ratelimit.New(redisClient)
	cacheClient := cache.New(redisClient)

	objectStore, err := ossstore.New(ossstore.Options{
		Endpoint:        cfg.OSS.Endpoint,
		PublicEndpoint:  cfg.OSS.PublicEndpoint,
		Region:          cfg.OSS.Region,
		Bucket:          cfg.OSS.Bucket,
		STSRoleARN:      cfg.OSS.STSRoleARN,
		STSEndpoint:     cfg.OSS.STSEndpoint,
		AccessKeyID:     cfg.OSS.AccessKeyID,
		AccessKeySecret: cfg.OSS.AccessKeySecret,
		PresignTTL:      cfg.OSS.PresignTTL,
	})
	if err != nil {
		return err
	}

	db, err := database.Open(ctx, database.Options{
		DSN:              cfg.Database.DSN,
		MaxOpenConns:     cfg.Database.MaxOpenConns,
		MaxIdleConns:     cfg.Database.MaxIdleConns,
		ConnMaxLifetime:  cfg.Database.ConnMaxLifetime,
		Logger:           log,
		SlowSQLThreshold: cfg.Server.SlowSQLThreshold,
	})
	if err != nil {
		return err
	}

	users := userrepo.New(db)
	auditRecorder := auditrepo.New(db)
	refreshTokens := refreshrepo.New(db)
	accessTokens := token.NewManager(cfg.Auth.JWTSecret, cfg.Auth.AccessTTL)
	authService := service.New(users, refreshTokens, accessTokens, cfg.Auth.RefreshTTL, cfg.Auth.BcryptCost, log)
	authHandler := handler.New(
		authService,
		cfg.Auth.RefreshTTL,
		cfg.Auth.CookieSecure,
		cfg.Auth.CookieDomain,
		cookieSameSite(cfg.Auth.CookieSameSite),
	).WithProtection(rateLimiter, cfg.RateLimit, cfg.Auth.JWTSecret)
	userHandler := userhandler.New()
	profiles := profilerepo.New(db)
	profileService := profileservice.New(profiles, log).
		WithCache(cacheClient, cfg.Cache.AIContextTTL)
	profileHandler := profilehandler.New(profileService)
	profileInternalHandler := profile.NewInternal(profileService)
	planRepo := planrepo.New(db)
	planService := planservice.New(planRepo, profiles, log)
	planHandler := planhandler.New(planService)
	planInternalHandler := plan.NewInternal(planService)
	profileService.WithAdoptedPlansProvider(func(ctx context.Context, userID uint64) (profiledto.AIAdoptedPlans, error) {
		summary, err := planService.AdoptedSummary(ctx, userID)
		if err != nil {
			return profiledto.AIAdoptedPlans{}, err
		}
		view := profiledto.AIAdoptedPlans{
			Available:       true,
			Count:           summary.Count,
			PlannedSessions: summary.PlannedSessions,
			PlannedSets:     summary.PlannedSets,
		}
		if summary.Latest != nil {
			view.Latest = &profiledto.AIAdoptedPlan{
				PlanID:     summary.Latest.PlanID,
				Goal:       summary.Latest.Goal,
				CycleWeeks: summary.Latest.CycleWeeks,
				SplitType:  summary.Latest.SplitType,
				AdoptedAt:  summary.Latest.AdoptedAt,
			}
		}
		return view, nil
	})
	files := filerepo.New(db)
	equipmentRepo := equipmentrepo.New(db)
	aiClient := ai.NewClientWithTimeouts(
		cfg.AI.BaseURL,
		cfg.AI.InternalSecret,
		cfg.AI.Timeout,
		cfg.AI.IndexTimeout,
		log,
	)
	fileService := fileservice.New(
		files,
		objectStore,
		equipmentRepo,
		aiClient,
		fileservice.Options{
			Env:                       cfg.Server.Env,
			MaxImageBytes:             int64(cfg.File.MaxImageMB) << 20,
			MaxDocBytes:               int64(cfg.File.MaxDocMB) << 20,
			MaxImagePixels:            cfg.File.MaxImagePixels,
			PresignTTL:                cfg.OSS.PresignTTL,
			PresignLimitPerHour:       cfg.File.PresignLimitPerHour,
			SignURLLimitPerHour:       cfg.File.SignURLLimitPerHour,
			GlobalMultiplier:          cfg.RateLimit.GlobalMultiplier,
			GlobalDailyQuotaBytes:     int64(cfg.File.GlobalDailyQuotaMB) << 20,
			DailyQuotaBytes:           int64(cfg.File.DailyQuotaMB) << 20,
			RateLimiter:               rateLimiter,
			PendingExpireAfter:        cfg.File.PendingExpireAfter,
			CleanupInterval:           cfg.File.CleanupInterval,
			StickerStyleVersionPixel:  cfg.Sticker.StyleVersionPixel,
			StickerStyleVersionCutout: cfg.Sticker.StyleVersionCutout,
			StickerWorkerInterval:     cfg.Sticker.WorkerInterval,
			StickerWorkerLease:        cfg.Sticker.WorkerLease,
			StickerRetryBase:          cfg.Sticker.RetryBase,
			StickerMaxAttempts:        cfg.Sticker.MaxAttempts,
			StickerTimeout:            cfg.Sticker.Timeout,
			StickerDailyLimit:         cfg.Sticker.DailyLimit,
			StickerUserConcurrency:    cfg.Sticker.UserConcurrency,
			StickerGlobalConcurrency:  cfg.Sticker.GlobalConcurrency,
		},
		log,
	).WithPrivacy(db).WithStickerRenderer(aiClient)
	fileService.WithStickerStyleProvider(profileService)
	fileHandler := filehandler.New(fileService)
	fileInternalHandler := file.NewInternal(fileService)
	checkinService := checkinservice.New(
		checkinrepo.New(db),
		aiClient,
		fileService,
		profileService,
		checkinservice.Options{
			TokenSecret: cfg.Auth.JWTSecret,
			TokenTTL:    10 * time.Minute,
		},
		log,
	)
	checkinHandler := checkinhandler.New(checkinService)
	fileService.WithStickerBackfiller(checkinService)
	profileService.WithCheckinStatsProvider(func(
		ctx context.Context,
		userID uint64,
	) (profiledto.AICheckinStats, error) {
		stats := checkinService.CheckinStats(ctx, userID, 7)
		if !stats.Available {
			return profiledto.AICheckinStats{
				Available: false,
				Reason:    "NO_CHECKIN_RECORDS",
			}, nil
		}
		days := stats.CheckinDays
		return profiledto.AICheckinStats{
			Available:           true,
			Recent7DAvgCalories: stats.AvgCaloriesMax,
			Recent7DCheckinDays: &days,
		}, nil
	})
	equipmentService := equipmentservice.New(equipmentRepo, files, fileService, log).
		WithCache(
			cacheClient,
			cfg.Cache.EquipmentCategoriesTTL,
			cfg.Cache.EquipmentListTTL,
			cfg.Cache.EquipmentDetailTTL,
		)
	planService.WithCatalog(equipmentService)
	workoutService := workout.New(db, planService, profileService.InvalidateAIContext)
	dailyService := daily.New(db, profileService.InvalidateAIContext)
	planService.WithActualTraining(workoutService.ActualTraining)
	profileService.WithTrainingStatsProvider(workoutService.TrainingStats)
	equipmentHandler := equipmenthandler.New(equipmentService)
	equipmentInternalHandler := equipment.NewInternal(equipmentService)
	adminUsers := userrepo.NewAdmin(db)
	adminUserService := userservice.NewAdmin(adminUsers, log)
	adminUserHandler := userhandler.NewAdmin(adminUserService)
	knowledgeRepo := knowledgerepo.New(db)
	equipmentService.WithKnowledgeVersionBumper(knowledgeRepo)
	knowledgeService := knowledgeservice.NewWithServices(knowledgeRepo, aiClient, fileService, log).
		WithTracker(knowledgeTracker)
	knowledgeHandler := knowledgehandler.New(knowledgeService, fileService)
	knowledgeInternalHandler := knowledge.NewInternal(knowledgeRepo, fileService)
	poseRepo := poserepo.New(db)
	poseService := poseservice.New(poseRepo, log).
		WithInvalidator(profileService.InvalidateAIContext).
		WithAIClient(aiClient).
		WithProfileProvider(profileService)
	poseHandler := posehandler.New(poseService)
	poseWorker := poseservice.NewWorker(poseService, cfg.Pose.WorkerInterval, log)
	profileService.WithPoseStatsProvider(poseService.AIPoseStats)
	chats := chatrepo.New(db)
	if recovered, err := chats.MarkStaleStreamingFailed(ctx, time.Now().Add(-10*time.Minute)); err != nil {
		log.Warn("recover stale chat streams failed", "error", err)
	} else if recovered > 0 {
		log.Info("recovered stale chat streams", "count", recovered)
	}
	chatService := chatservice.New(chats, aiClient, log).WithResources(workoutService.ResourceFacts).
		WithLimiter(chatlimiter.NewRedis(redisClient, cfg.RateLimit.ChatGenerationTTL, cfg.RateLimit.ChatConcurrency)).
		WithTracker(chatTracker).
		WithEquipmentChecker(equipmentService).
		WithImageChecker(fileService).
		WithPlanSaver(planService)
	chatHandler := chathandler.New(chatService, chatRegistry)
	knowledgeWorker := knowledgeservice.NewWorker(knowledgeRepo, aiClient, knowledgeservice.WorkerOptions{
		Interval:  cfg.Knowledge.WorkerInterval,
		Lease:     cfg.Knowledge.WorkerLease,
		RetryBase: cfg.Knowledge.WorkerRetryBase,
	}, log)

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	pgDB, err := database.OpenPostgres(cfg.PG.DSN)
	if err != nil {
		return err
	}
	if pgDB != nil {
		defer func() { _ = pgDB.Close() }()
	}
	checkers := []health.Checker{
		health.MySQL(sqlDB),
		health.Postgres(pgDB),
		health.CheckerFunc{CheckName: "redis", Fn: func(ctx context.Context) error {
			return redisclient.Health(ctx, redisClient)
		}},
		health.CheckerFunc{CheckName: "oss", Fn: objectStore.ProbeWritable},
	}
	healthHandler := health.New(log, checkers...).WithDrainCheck(drainState.Draining)
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	health.LogStartup(startupCtx, log, checkers...)
	cancelStartup()

	engine := gin.New()
	engine.RemoteIPHeaders = []string{"X-Real-IP"}
	if err := engine.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		return err
	}
	engine.Use(
		middleware.RequestID(),
		middleware.AccessLog(log, cfg.Server.SlowRequestThreshold),
		middleware.Recovery(log),
		middleware.ErrorHandler(log),
		middleware.SecurityHeaders(),
		middleware.CORS(cfg.Server.AllowedOrigins),
		middleware.CSRFProtection(cfg.Server.AllowedOrigins),
		middleware.RejectWhenDraining(drainState),
	)
	engine.GET("/healthz", healthHandler.Health)
	engine.GET("/readyz", healthHandler.Ready)
	engine.NoRoute(func(c *gin.Context) {
		c.Error(apperr.ErrNotFound)
	})
	auth.RegisterPublicSite(engine, cfg.Site, log)
	auth.RegisterRoutes(engine, authHandler, auth.RouteLimits{
		Login: authHandler.Source("login"), Register: authHandler.Source("register"), Refresh: authHandler.Source("refresh"),
	})

	protected := engine.Group("/api/v1")
	protected.Use(middleware.Auth(accessTokens, users), middleware.ResourceLimits(rateLimiter, resourceLimits(cfg)))
	protected.GET("/users/me", userHandler.Me)
	rightsService := &rights.Service{DB: db, Redis: redisClient, Namespace: cfg.Server.Env, ClearCookie: authHandler.ClearSessionCookie, Purge: aiClient.PurgePrivate, Sweep: objectStore.SweepPrivate}
	rightsService.Register(protected, protected.Group("/admin"), rateLimiter)
	auth.RegisterConfirmations(protected, db)
	privacy.ConfigureProcessors(cfg.Server.Env, os.Getenv("LEFIT_PRIVACY_PROCESSORS"))
	privacy.Register(protected, db, profileService.InvalidateAIContext)
	profile.RegisterRoutes(protected, profileHandler)
	equipment.RegisterUserRoutes(protected, equipmentHandler)
	chat.RegisterRoutes(protected, chatHandler)
	plan.RegisterRoutes(protected, planHandler)
	workout.Register(protected, workoutService)
	daily.Register(protected, dailyService)
	memories := memory.New(db, aiClient).WithPrivacy().WithLimits(rateLimiter, cfg.RateLimit.MemoryPerMinute, cfg.RateLimit.GlobalMultiplier)
	memories.Register(protected)
	pose.RegisterRoutes(protected, poseHandler, middleware.RateLimit(rateLimiter, middleware.RateLimitOptions{
		Scope:   "pose:events",
		Limit:   cfg.RateLimit.PoseEventsPerMinute,
		Window:  time.Minute,
		KeyFunc: middleware.RateLimitUserSessionKey,
		Error:   apperr.ErrPoseEventRateLimited,
		Log:     log,
	}))

	adminGroup := protected.Group("/admin")
	adminGroup.Use(
		middleware.RequireRole("ADMIN"),
		middleware.AdminAudit(auditRecorder, log),
	)
	adminGroup.GET("/ping", authHandler.AdminPing)
	equipment.RegisterAdminRoutes(adminGroup, equipmentHandler)
	knowledge.RegisterAdminRoutes(adminGroup, knowledgeHandler)
	pose.RegisterAdminRoutes(adminGroup, poseHandler)
	file.RegisterRoutes(protected, fileHandler)
	file.RegisterStickerRoutes(protected, fileHandler)
	checkin.RegisterRoutes(protected, checkinHandler)
	journal.Register(protected, db, aiClient)
	user.RegisterAdminRoutes(adminGroup, adminUserHandler)

	server := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// SSE responses are long-lived; per-request cancellation and heartbeats bound them.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	internalEngine := gin.New()
	if err := internalEngine.SetTrustedProxies(nil); err != nil {
		return err
	}
	internalEngine.Use(
		middleware.RequestID(),
		middleware.AccessLog(log, cfg.Server.SlowRequestThreshold),
		middleware.Recovery(log),
		middleware.ErrorHandler(log),
		middleware.SecurityHeaders(),
		middleware.InternalAuth(cfg.AI.InternalSecret),
		middleware.InternalSource(cfg.Internal.AllowedCIDRs),
		middleware.RejectWhenDraining(drainState),
		middleware.RateLimit(rateLimiter, middleware.RateLimitOptions{
			Scope:   "internal",
			Limit:   cfg.RateLimit.InternalPerMinute,
			Window:  time.Minute,
			KeyFunc: middleware.RateLimitInternalKey,
			Error:   apperr.ErrInternalRateLimited,
			Log:     log,
		}),
	)
	internalEngine.NoRoute(func(c *gin.Context) {
		c.Error(apperr.ErrNotFound)
	})
	privacy.Internal(internalEngine, db)
	profile.RegisterInternalRoutes(internalEngine, profileInternalHandler)
	equipment.RegisterInternalRoutes(internalEngine, equipmentInternalHandler)
	plan.RegisterInternalRoutes(internalEngine, planInternalHandler)
	knowledge.RegisterInternalRoutes(internalEngine, knowledgeInternalHandler)
	file.RegisterInternalRoutes(internalEngine, fileInternalHandler)
	checkin.RegisterInternalRoutes(internalEngine, checkinHandler)
	daily.RegisterInternal(internalEngine, dailyService)
	workout.RegisterChatFacts(internalEngine, workoutService)
	memories.RegisterInternal(internalEngine)

	internalServer := &http.Server{
		Addr:              cfg.Internal.Addr,
		Handler:           internalEngine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	servers := []*http.Server{server, internalServer}
	errCh := make(chan error, len(servers))
	for _, current := range servers {
		go func(current *http.Server) {
			errCh <- current.ListenAndServe()
		}(current)
	}
	log.Info("api listening", "addr", cfg.Server.Addr)
	log.Info("internal api listening", "addr", cfg.Internal.Addr)

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	workers.Add(1)
	go func() { defer workers.Done(); rightsService.Run(workerCtx) }()
	workers.Add(1)
	go func() { defer workers.Done(); memories.Run(workerCtx) }()
	if cfg.Knowledge.WorkerEnabled {
		workers.Add(1)
		go func() {
			defer workers.Done()
			knowledgeWorker.Run(workerCtx)
		}()
		log.Info("knowledge index worker started")
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		fileService.RunCleanup(workerCtx)
	}()
	log.Info("file cleanup worker started", "interval", cfg.File.CleanupInterval.String())
	if cfg.Sticker.WorkerEnabled {
		workers.Add(1)
		go func() {
			defer workers.Done()
			fileService.RunStickerWorker(workerCtx)
		}()
		log.Info("sticker worker started", "interval", cfg.Sticker.WorkerInterval.String())
	}
	if cfg.Pose.WorkerEnabled {
		workers.Add(1)
		go func() {
			defer workers.Done()
			poseWorker.Run(workerCtx)
		}()
		log.Info("pose expiry worker started", "interval", cfg.Pose.WorkerInterval.String())
	}

	shutdown := func() error {
		drainState.BeginDrain()
		log.Info("draining started")
		cancelWorker()

		drainCtx, cancelDrain := context.WithTimeout(context.Background(), cfg.Server.DrainTimeout)
		defer cancelDrain()

		if err := chatRegistry.Shutdown(drainCtx); err != nil {
			log.Warn("active SSE streams did not close in time", "error", err)
		}
		httpCtx, cancelHTTP := context.WithTimeout(drainCtx, cfg.Server.ShutdownTimeout)
		serverErr := shutdownServers(httpCtx, servers)
		cancelHTTP()
		if err := chatTracker.Shutdown(drainCtx); err != nil {
			log.Warn("chat background tasks did not stop in time", "error", err)
		}
		if err := knowledgeTracker.Shutdown(drainCtx); err != nil {
			log.Warn("knowledge background tasks did not stop in time", "error", err)
		}

		workersDone := make(chan struct{})
		go func() {
			workers.Wait()
			close(workersDone)
		}()
		workerWaitCtx, cancelWorkerWait := context.WithTimeout(drainCtx, cfg.Server.WorkerShutdownTimeout)
		select {
		case <-workersDone:
		case <-workerWaitCtx.Done():
			log.Warn("background workers did not stop in time")
		}
		cancelWorkerWait()

		aiClient.CloseIdleConnections()
		if sqlDB != nil {
			_ = sqlDB.Close()
		}
		log.Info("shutdown complete")
		return serverErr
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case err := <-errCh:
		shutdownErr := shutdown()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return shutdownErr
	case sig := <-quit:
		log.Info("shutting down", "signal", sig.String())
	}

	return shutdown()
}

func shutdownServers(ctx context.Context, servers []*http.Server) error {
	errCh := make(chan error, len(servers))
	for _, server := range servers {
		go func(server *http.Server) {
			errCh <- server.Shutdown(ctx)
		}(server)
	}
	var firstErr error
	for range servers {
		if err := <-errCh; err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func cookieSameSite(value string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

package app

import (
	"authcenterapi/internal/handler/rest"
	"authcenterapi/internal/provider"
	"authcenterapi/internal/repository"
	"authcenterapi/internal/service"
	"authcenterapi/util"
	"zaplio/shared/constant"
	"zaplio/shared/pkg/logger"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func Run(cfg *util.Config) {
	ctx := context.WithValue(context.Background(), constant.CtxReqIDKey, "MAIN")

	log := logger.NewLogger(logger.LoggerConfig{
		Dir:        util.Configuration.Logger.Dir,
		FileName:   util.Configuration.Logger.FileName,
		MaxBackups: util.Configuration.Logger.MaxBackups,
		MaxSize:    util.Configuration.Logger.MaxSize,
		MaxAge:     util.Configuration.Logger.MaxAge,
		Compress:   util.Configuration.Logger.Compress,
		LocalTime:  util.Configuration.Logger.LocalTime,
		Level:      util.Configuration.Logger.Level,
	})

	db, err := provider.NewPostgresConnection(ctx)
	if err != nil {
		log.Errorfctx(logger.AppLog, ctx, false, "Failed connect to PostgreSQL: %v", err)
		return
	}

	redis, err := provider.NewRedisConnection(ctx)
	if err != nil {
		log.Errorfctx(logger.AppLog, ctx, false, "Failed connect to Redis: %v", err)
		return
	}
	repo := repository.NewRepository(log, db)
	svc := service.NewService(log, redis, repo)

	server := &http.Server{}
	go func(log logger.ILogger, svc service.IService) {
		app := rest.NewRest(log, svc)
		addr := fmt.Sprintf(":%v", util.Configuration.Server.Port)
		server, err = app.CreateServer(addr)
		if err != nil {
			log.Errorfctx(logger.AppLog, ctx, false, "Failed to create server: %v", err)
		}

		log.Infofctx(logger.AppLog, ctx, "Server running at: %s", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Errorfctx(logger.AppLog, ctx, false, "Server error: %v", err)
		}

	}(log, svc)

	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, os.Interrupt, syscall.SIGTERM)

	sig := <-shutdownCh
	log.Infofctx(logger.AppLog, ctx, "Receiving signal: %s", sig)

	func() {
		shutdownCtx, cancel := context.WithTimeout(ctx, util.Configuration.Server.ShutdownTimeout)
		defer cancel()
		server.Shutdown(shutdownCtx)

		log.Infofctx(logger.AppLog, ctx, "Successfully stop Application.")
	}()

}

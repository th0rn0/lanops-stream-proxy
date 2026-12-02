package main

import (
	"lanops/obs-proxy-bridge/api"
	"lanops/obs-proxy-bridge/internal/channels"
	"lanops/obs-proxy-bridge/internal/config"
	"lanops/obs-proxy-bridge/internal/dbstreams"
	"lanops/obs-proxy-bridge/internal/mediamtx"
	"lanops/obs-proxy-bridge/internal/obs"

	"os"
	"time"

	"github.com/andreykaipov/goobs"
	"github.com/rs/zerolog"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var (
	logger          zerolog.Logger
	cfg             config.Config
	msgCh           = make(chan channels.MsgCh, 20)
	dbStreamsClient *dbstreams.Client
	mediamtxClient  *mediamtx.Client
	obsClient       *obs.Client
)

func main() {
	logger = zerolog.New(
		zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339},
	).Level(zerolog.TraceLevel).With().Timestamp().Caller().Logger()
	logger.Info().Msg("Initializing Stream Proxy")

	logger.Info().Msg("Loading Config")
	cfg = config.Load()

	db, err := gorm.Open(sqlite.Open(cfg.DbPath), &gorm.Config{})
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed Connecting to DB")
	}
	if err := db.AutoMigrate(dbstreams.Stream{}); err != nil {
		logger.Fatal().Err(err).Msg("Failed to migrate DB")
	}

	goobsClient, err := goobs.New(cfg.ObsWebSocketAddress, goobs.WithPassword(cfg.ObsWebSocketPassword))
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed Connecting to OBS")
	}

	dbStreamsClient, err = dbstreams.New(cfg, db)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to create DB Streams Client")
	}

	mediamtxClient, err = mediamtx.New(cfg, dbStreamsClient, msgCh)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to create MediaMTX Client")
	}

	obsClient, err = obs.New(cfg, dbStreamsClient, goobsClient, msgCh)
	if err != nil {
		logger.Fatal().Err(err).Msg("Failed to OBS Client")
	}

	logger.Info().Msg("Checking if Proxy Scene exists in OBS")
	if err := obsClient.InitProxyScene(); err != nil {
		logger.Fatal().Err(err.Err).Msg("Cannot create OBS Scene")
	}

	logger.Info().Msg("Starting Proxy Stream")

	// Message Channel
	go func() {
		for msg := range msgCh {
			logger.Info().Msg(msg.Message)
		}
	}()

	logger.Info().Msg("Starting API")
	go api.Run()

	logger.Info().Msg("Starting Stream Syncs")
	go func() {
		c := time.Tick(7 * time.Second)
		for range c {
			logSyncErrors(logger, mediamtxClient.SyncStreams(), obsClient.SyncStreams())
		}
	}()

	logger.Info().Msg("Starting Active Stream Rotation")
	c := time.Tick(30 * time.Second)
	for range c {
		if err := obsClient.RotateActiveStream(); err != nil {
			logger.Error().Err(err.Err).Msg(err.Message)
		}
	}
}

// logSyncErrors logs MediaMTX and OBS sync failures independently so a nil
// MediaMTX result is never read when only OBS fails (issue #4).
func logSyncErrors(l zerolog.Logger, mtxErr *mediamtx.ClientError, obsErr *obs.ClientError) {
	if mtxErr != nil {
		l.Error().Err(mtxErr.Err).Msg(mtxErr.Message)
	}
	if obsErr != nil {
		l.Error().Err(obsErr.Err).Msg(obsErr.Message)
	}
}

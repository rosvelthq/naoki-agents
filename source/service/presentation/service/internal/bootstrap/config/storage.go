package config

import (
	"fmt"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// StorageConfig holds the media (image) storage settings. The backend
// URL and service-role key are shared with the rest of Supabase via
// [ApplicationConfig]; only the bucket and signed-URL lifetime are
// storage-specific.
type StorageConfig struct {
	Bucket       string
	SignedURLTTL time.Duration
}

func loadStorage() (StorageConfig, error) {
	ttlSeconds, err := env.GetInt("MEDIA_SIGNED_URL_TTL_SECONDS").PositiveDefault(60)
	if err != nil {
		return StorageConfig{}, fmt.Errorf("MEDIA_SIGNED_URL_TTL_SECONDS: %w", err)
	}
	return StorageConfig{
		Bucket:       env.GetString("MEDIA_BUCKET").Default("media"),
		SignedURLTTL: time.Duration(ttlSeconds) * time.Second,
	}, nil
}

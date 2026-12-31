package settings

import (
	"context"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
)

type Service struct {
	store db.Store
}

func NewService(store db.Store) *Service {
	return &Service{store: store}
}

func (s *Service) Get(ctx context.Context) (db.SystemSettings, error) {
	return s.store.GetSettings(ctx)
}

func (s *Service) Save(ctx context.Context, cfg db.SystemSettings) error {
	if cfg.SiteTitle == "" {
		cfg.SiteTitle = "局域网文件共享系统"
	}
	if cfg.TrashRetentionDays <= 0 {
		cfg.TrashRetentionDays = 30
	}
	return s.store.SaveSettings(ctx, cfg)
}

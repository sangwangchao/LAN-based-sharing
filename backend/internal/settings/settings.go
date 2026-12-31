package settings

import (
	"context"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type Service struct {
	store store.Store
}

func New(store store.Store) *Service {
	return &Service{store: store}
}

func (s *Service) Get(ctx context.Context) (store.SystemSettings, error) {
	return s.store.GetSettings(ctx)
}

func (s *Service) Save(ctx context.Context, cfg store.SystemSettings) error {
	if cfg.SiteTitle == "" {
		cfg.SiteTitle = "局域网文件共享系统"
	}
	if cfg.TrashRetentionDays <= 0 {
		cfg.TrashRetentionDays = 30
	}
	return s.store.SaveSettings(ctx, cfg)
}

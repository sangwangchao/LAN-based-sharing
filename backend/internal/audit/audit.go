package audit

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type Service struct {
	store store.Store
}

func New(store store.Store) *Service {
	return &Service{store: store}
}

func (s *Service) Record(ctx context.Context, id acl.Identity, action, targetPath, extraPath string, sizeBytes int64, status string, detail any) {
	detailJSON := ""
	if detail != nil {
		if raw, err := json.Marshal(detail); err == nil {
			detailJSON = string(raw)
		}
	}
	clientType := id.ClientType
	if clientType == "" {
		clientType = "web"
	}
	_ = s.store.InsertAuditLog(ctx, store.AuditLog{
		CreatedAt:  time.Now(),
		ClientIP:   id.ClientIP,
		ClientType: clientType,
		ActorName:  id.Username,
		ActorRole:  id.Role,
		Action:     action,
		TargetPath: targetPath,
		ExtraPath:  extraPath,
		SizeBytes:  sizeBytes,
		Status:     status,
		DetailJSON: detailJSON,
	})
}

func (s *Service) Query(ctx context.Context, f store.AuditFilter) ([]store.AuditLog, error) {
	return s.store.ListAuditLogs(ctx, f)
}

// ExportCSV writes UTF-8 BOM + CSV rows so Windows Excel opens Chinese cleanly.
func (s *Service) ExportCSV(ctx context.Context, f store.AuditFilter, w io.Writer) error {
	f.Limit = 1000
	logs, err := s.store.ListAuditLogs(ctx, f)
	if err != nil {
		return err
	}
	// UTF-8 BOM
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"时间", "客户端IP", "客户端类型", "操作者", "角色", "动作", "目标路径", "附加路径", "大小(Bytes)", "状态", "详情"})
	for _, l := range logs {
		_ = cw.Write([]string{
			l.CreatedAt.Format("2006-01-02 15:04:05"),
			l.ClientIP,
			l.ClientType,
			l.ActorName,
			l.ActorRole,
			l.Action,
			l.TargetPath,
			l.ExtraPath,
			strconv.FormatInt(l.SizeBytes, 10),
			l.Status,
			l.DetailJSON,
		})
	}
	cw.Flush()
	return cw.Error()
}

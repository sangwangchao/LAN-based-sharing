package api

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/uploadpolicy"
)

type fileListItem struct {
	Name        string          `json:"name"`
	Path        string          `json:"path"`
	IsDir       bool            `json:"is_dir"`
	Size        int64           `json:"size"`
	ModTime     time.Time       `json:"mod_time"`
	Note        string          `json:"note,omitempty"`
	Tags        []db.Tag        `json:"tags,omitempty"`
	Permissions acl.Permissions `json:"permissions"`
}

func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	reqPath := r.URL.Query().Get("path")
	full, norm, ok := s.repoFullPath(reqPath)
	if !ok {
		writeError(w, http.StatusForbidden, "路径非法或受系统保护")
		return
	}

	dirPerms, err := s.ACL.Evaluate(r.Context(), id, norm)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !dirPerms.CanRead {
		hasDesc, _ := s.ACL.HasReadableDescendant(r.Context(), id, norm)
		if !hasDesc {
			writeError(w, http.StatusForbidden, "无权查看该目录")
			return
		}
	}

	entries, err := os.ReadDir(full)
	if err != nil {
		writeError(w, http.StatusNotFound, "目录不存在")
		return
	}

	var items []fileListItem
	var relPaths []string
	for _, entry := range entries {
		if entry.Name() == acl.TrashDirName {
			continue
		}
		childRel := path.Join(norm, entry.Name())
		childPerms, err := s.ACL.Evaluate(r.Context(), id, childRel)
		if err != nil {
			continue
		}
		if !childPerms.CanRead {
			if entry.IsDir() {
				hasDesc, _ := s.ACL.HasReadableDescendant(r.Context(), id, childRel)
				if !hasDesc {
					continue
				}
			} else {
				continue
			}
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		relPaths = append(relPaths, childRel)
		items = append(items, fileListItem{
			Name:        entry.Name(),
			Path:        childRel,
			IsDir:       entry.IsDir(),
			Size:        info.Size(),
			ModTime:     info.ModTime(),
			Permissions: childPerms,
		})
	}

	metaMap, _ := s.Store.GetFileMetadataByPaths(r.Context(), relPaths)
	for i := range items {
		if fm, ok := metaMap[items[i].Path]; ok {
			items[i].Note = fm.Note
			items[i].Tags = fm.Tags
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"path":        norm,
		"permissions": dirPerms,
		"items":       items,
	})
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	full, norm, ok := s.repoFullPath(r.URL.Query().Get("path"))
	if !ok {
		writeError(w, http.StatusForbidden, "路径非法")
		return
	}
	perms, err := s.ACL.Evaluate(r.Context(), id, norm)
	if err != nil || !perms.CanDownload {
		s.Audit.Record(r.Context(), id, "download", norm, "", 0, "denied", nil)
		writeError(w, http.StatusForbidden, "无权下载或查看该文件")
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		writeError(w, http.StatusNotFound, "文件不存在")
		return
	}
	f, err := os.Open(full)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "打开文件失败")
		return
	}
	defer f.Close()

	inline := r.URL.Query().Get("inline") == "1"
	if !inline {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	}
	s.Audit.Record(r.Context(), id, "download", norm, "", info.Size(), "success", map[string]bool{"inline": inline})
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (s *Server) handleFileBatchDownload(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var paths []string
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Paths []string `json:"paths"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, "参数错误")
			return
		}
		paths = body.Paths
	} else {
		_ = r.ParseForm()
		_ = json.Unmarshal([]byte(r.FormValue("paths")), &paths)
	}
	if len(paths) == 0 {
		writeError(w, http.StatusBadRequest, "未选择任何文件")
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="batch-download.zip"`)
	zw := zip.NewWriter(w)
	defer zw.Close()

	var totalSize int64
	for _, p := range paths {
		full, norm, ok := s.repoFullPath(p)
		if !ok {
			continue
		}
		perms, err := s.ACL.Evaluate(r.Context(), id, norm)
		if err != nil || !perms.CanDownload {
			continue
		}
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			totalSize += info.Size()
			addFileToZip(zw, full, info.Name())
		} else {
			baseDir := filepath.Dir(full)
			_ = filepath.Walk(full, func(cur string, fi os.FileInfo, walkErr error) error {
				if walkErr != nil || fi.IsDir() {
					return nil
				}
				rel, err := filepath.Rel(baseDir, cur)
				if err != nil {
					return nil
				}
				totalSize += fi.Size()
				addFileToZip(zw, cur, filepath.ToSlash(rel))
				return nil
			})
		}
	}
	s.Audit.Record(r.Context(), id, "batch_download", strings.Join(paths, ","), "", totalSize, "success", nil)
}

func addFileToZip(zw *zip.Writer, fullPath, zipName string) {
	f, err := os.Open(fullPath)
	if err != nil {
		return
	}
	defer f.Close()
	w, err := zw.Create(zipName)
	if err != nil {
		return
	}
	_, _ = io.Copy(w, f)
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的上传请求")
		return
	}

	targetDir := "/"
	conflict := "normal"
	var uploadedPath string
	var uploadedSize int64
	action := "upload"

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "读取上传流失败")
			return
		}
		switch part.FormName() {
		case "path":
			raw, _ := io.ReadAll(io.LimitReader(part, 4096))
			targetDir = strings.TrimSpace(string(raw))
		case "conflict":
			raw, _ := io.ReadAll(io.LimitReader(part, 64))
			conflict = strings.ToLower(strings.TrimSpace(string(raw)))
		case "file":
			filename := filepath.Base(strings.TrimSpace(part.FileName()))
			dirFull, dirNorm, ok := s.repoFullPath(targetDir)
			if !ok {
				writeError(w, http.StatusForbidden, "目标目录非法")
				return
			}
			perms, err := s.ACL.Evaluate(r.Context(), id, dirNorm)
			if err != nil || !perms.CanUpload {
				s.Audit.Record(r.Context(), id, "upload", path.Join(dirNorm, filename), "", 0, "denied", nil)
				writeError(w, http.StatusForbidden, "当前目录无上传权限")
				return
			}

			pol, _ := s.UploadPolicy.EffectivePolicy(r.Context(), dirNorm)
			if err := uploadpolicy.ValidateFile(pol, filename, 0); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}

			finalName := filename
			dstFull := filepath.Join(dirFull, finalName)
			_, statErr := os.Stat(dstFull)
			exists := statErr == nil

			if exists {
				switch conflict {
				case "skip":
					writeJSON(w, http.StatusOK, map[string]any{"skipped": true, "name": filename})
					return
				case "overwrite":
					if !perms.CanOverwrite {
						writeError(w, http.StatusForbidden, "当前用户无覆盖同名文件权限")
						return
					}
					action = "upload_overwrite"
				default:
					finalName = uploadpolicy.ResolveAutoRename(dirFull, filename)
					dstFull = filepath.Join(dirFull, finalName)
				}
			}

			if err := os.MkdirAll(dirFull, 0o775); err != nil {
				writeError(w, http.StatusInternalServerError, "无法创建目标目录")
				return
			}
			tmpFile, err := os.CreateTemp(dirFull, ".upload-*")
			if err != nil {
				writeError(w, http.StatusInternalServerError, "无法创建临时文件")
				return
			}
			tmpName := tmpFile.Name()

			var reader io.Reader = part
			if pol.MaxFileSizeBytes > 0 {
				reader = io.LimitReader(part, pol.MaxFileSizeBytes+1)
			}
			written, copyErr := io.Copy(tmpFile, reader)
			closeErr := tmpFile.Close()
			if copyErr != nil || closeErr != nil {
				_ = os.Remove(tmpName)
				writeError(w, http.StatusInternalServerError, "写入文件失败")
				return
			}
			if pol.MaxFileSizeBytes > 0 && written > pol.MaxFileSizeBytes {
				_ = os.Remove(tmpName)
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("文件超过单文件大小上限 (%d MB)", pol.MaxFileSizeBytes/(1024*1024)))
				return
			}
			if err := s.Quota.CheckAdmission(r.Context(), dirNorm, written); err != nil {
				_ = os.Remove(tmpName)
				writeError(w, http.StatusInsufficientStorage, err.Error())
				return
			}

			if err := os.Rename(tmpName, dstFull); err != nil {
				_ = os.Remove(tmpName)
				writeError(w, http.StatusInternalServerError, "落盘替换失败")
				return
			}

			uploadedPath = path.Join(dirNorm, finalName)
			uploadedSize = written
			s.Quota.InvalidatePath(dirNorm)
			s.DupCheck.Add(uploadedPath)
			s.Audit.Record(r.Context(), id, action, uploadedPath, "", uploadedSize, "success", map[string]string{"conflict": conflict})
		}
	}

	if uploadedPath == "" {
		writeError(w, http.StatusBadRequest, "未接收到上传文件")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": uploadedPath, "size": uploadedSize})
}

func (s *Server) handleFileCreate(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var req struct {
		DirPath string `json:"dir_path"`
		Name    string `json:"name"`
		IsDir   bool   `json:"is_dir"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." || name == acl.TrashDirName {
		writeError(w, http.StatusBadRequest, "名称不合法")
		return
	}
	dirFull, dirNorm, ok := s.repoFullPath(req.DirPath)
	if !ok {
		writeError(w, http.StatusForbidden, "目录非法")
		return
	}
	perms, err := s.ACL.Evaluate(r.Context(), id, dirNorm)
	if err != nil || !perms.CanCreate {
		writeError(w, http.StatusForbidden, "当前目录无新建权限")
		return
	}

	dstFull := filepath.Join(dirFull, name)
	if _, err := os.Stat(dstFull); err == nil {
		writeError(w, http.StatusConflict, "同名文件或目录已存在")
		return
	}

	relTarget := path.Join(dirNorm, name)
	if req.IsDir {
		if err := os.MkdirAll(dstFull, 0o775); err != nil {
			writeError(w, http.StatusInternalServerError, "创建目录失败")
			return
		}
		s.Audit.Record(r.Context(), id, "create_dir", relTarget, "", 0, "success", nil)
	} else {
		if err := s.Quota.CheckAdmission(r.Context(), dirNorm, int64(len(req.Content))); err != nil {
			writeError(w, http.StatusInsufficientStorage, err.Error())
			return
		}
		if err := os.WriteFile(dstFull, []byte(req.Content), 0o664); err != nil {
			writeError(w, http.StatusInternalServerError, "创建文件失败")
			return
		}
		s.Quota.InvalidatePath(dirNorm)
		s.DupCheck.Add(relTarget)
		s.Audit.Record(r.Context(), id, "create_file", relTarget, "", int64(len(req.Content)), "success", nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": relTarget})
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var req struct {
		Path    string `json:"path"`
		NewName string `json:"new_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	newName := strings.TrimSpace(req.NewName)
	if newName == "" || strings.ContainsAny(newName, `/\`) || newName == "." || newName == ".." || newName == acl.TrashDirName {
		writeError(w, http.StatusBadRequest, "新名称不合法")
		return
	}

	srcFull, srcNorm, ok := s.repoFullPath(req.Path)
	if !ok || srcNorm == "/" {
		writeError(w, http.StatusForbidden, "路径非法")
		return
	}
	perms, err := s.ACL.Evaluate(r.Context(), id, srcNorm)
	if err != nil || !perms.CanRename {
		writeError(w, http.StatusForbidden, "无权重命名该文件")
		return
	}

	dstRel := path.Join(path.Dir(srcNorm), newName)
	dstFull, dstNorm, ok := s.repoFullPath(dstRel)
	if !ok {
		writeError(w, http.StatusForbidden, "目标路径非法")
		return
	}
	if _, err := os.Stat(dstFull); err == nil {
		writeError(w, http.StatusConflict, "目标名称已存在")
		return
	}
	if err := os.Rename(srcFull, dstFull); err != nil {
		writeError(w, http.StatusInternalServerError, "重命名失败")
		return
	}

	_ = s.Store.RenameFileMetadataPath(r.Context(), srcNorm, dstNorm)
	s.DupCheck.Rename(srcNorm, dstNorm)
	s.Audit.Record(r.Context(), id, "rename_move", dstNorm, srcNorm, 0, "success", nil)
	writeJSON(w, http.StatusOK, map[string]any{"path": dstNorm})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var req struct {
		Path      string `json:"path"`
		Permanent bool   `json:"permanent"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	_, norm, ok := s.repoFullPath(req.Path)
	if !ok || norm == "/" {
		writeError(w, http.StatusForbidden, "禁止删除系统根目录或受保护路径")
		return
	}

	perms, err := s.ACL.Evaluate(r.Context(), id, norm)
	if err != nil || !perms.CanDelete {
		s.Audit.Record(r.Context(), id, "delete_to_trash", norm, "", 0, "denied", nil)
		writeError(w, http.StatusForbidden, "当前用户无权删除该文件")
		return
	}

	if req.Permanent {
		if id.Role != "admin" && !id.AllowPermanentDelete {
			s.Audit.Record(r.Context(), id, "delete_permanent", norm, "", 0, "denied", map[string]string{"reason": "permanent delete not permitted"})
			writeError(w, http.StatusForbidden, "当前终端或账号不允许跳过回收站永久删除")
			return
		}
		sz, isDir, err := s.Trash.PermanentDelete(r.Context(), norm)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if isDir {
			s.DupCheck.RemovePrefix(norm)
		} else {
			s.DupCheck.Remove(norm)
		}
		s.Quota.InvalidatePath(path.Dir(norm))
		s.Audit.Record(r.Context(), id, "delete_permanent", norm, "", sz, "success", map[string]string{"whitelist_label": id.WhitelistLabel})
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "permanent": true})
		return
	}

	item, err := s.Trash.MoveToTrash(r.Context(), norm, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if item.IsDir {
		s.DupCheck.RemovePrefix(norm)
	} else {
		s.DupCheck.Remove(norm)
	}
	s.Quota.InvalidatePath(path.Dir(norm))
	s.Audit.Record(r.Context(), id, "delete_to_trash", norm, item.TrashRelPath, item.SizeBytes, "success", map[string]any{"trash_id": item.ID, "whitelist_label": id.WhitelistLabel})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "permanent": false, "trash_id": item.ID})
}

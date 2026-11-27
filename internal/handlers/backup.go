package handlers

import (
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/Grivvus/ym/internal/api"
	"github.com/Grivvus/ym/internal/service"
)

type BackupHandlers struct {
	logger        *slog.Logger
	backupService service.BackupService
	authService   service.AuthService
}

func (h BackupHandlers) Backup(w http.ResponseWriter, r *http.Request, params api.BackupParams) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}

	settings := service.BackupSettings{
		IncludeImages:           params.IncludeImages != nil && *params.IncludeImages,
		IncludeTranscodedTracks: params.IncludeTranscodedTracks != nil && *params.IncludeTranscodedTracks,
	}
	backupID, err := h.backupService.StartBackupOperation(r.Context(), settings)
	if err != nil {
		if _, ok := errors.AsType[service.ErrAlreadyExists](err); ok {
			_ = WriteError(w, http.StatusConflict, err)
			return
		}
		_ = WriteError(w, http.StatusInternalServerError, err)
		return
	}

	_ = WriteJSON(w, http.StatusAccepted, api.BackupStatusResponse{
		BackupId:                backupID,
		Status:                  api.Pending,
		IncludeImages:           settings.IncludeImages,
		IncludeTranscodedTracks: settings.IncludeTranscodedTracks,
	})
}

func (h BackupHandlers) GetBackupStatus(
	w http.ResponseWriter, r *http.Request, backupID string,
) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}

	resp, err := h.backupService.CheckBackupOperation(r.Context(), backupID)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			_ = WriteError(w, http.StatusNotFound, err)
			return
		}
		if errors.Is(err, service.ErrBadParams) {
			_ = WriteError(w, http.StatusBadRequest, err)
			return
		}
		_ = WriteError(w, http.StatusInternalServerError, err)
		return
	}

	_ = WriteJSON(w, http.StatusOK, resp)
}

func (h BackupHandlers) DownloadBackup(
	w http.ResponseWriter, r *http.Request, backupID string,
) {
	h.serveBackupArchive(w, r, backupID)
}

func (h BackupHandlers) DownloadBackupHead(
	w http.ResponseWriter, r *http.Request, backupID string,
) {
	h.serveBackupArchive(w, r, backupID)
}

func (h BackupHandlers) serveBackupArchive(
	w http.ResponseWriter, r *http.Request, backupID string,
) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}

	backup, err := h.backupService.DownloadBackup(r.Context(), backupID)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			_ = WriteError(w, http.StatusNotFound, err)
			return
		}
		if errors.Is(err, service.ErrBadParams) {
			_ = WriteError(w, http.StatusConflict, err)
			return
		}
		_ = WriteError(w, http.StatusInternalServerError, err)
		return
	}
	defer func() { _ = backup.Reader.Close() }()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{
		"filename": backup.DownloadName,
	}))
	w.Header().Set("Cache-Control", "no-store")
	if etag := quotedETag(backup.ETag); etag != "" {
		w.Header().Set("ETag", etag)
	}

	http.ServeContent(w, r, backup.DownloadName, backup.ModTime.Truncate(time.Second), backup.Reader)
}

func (h BackupHandlers) Restore(w http.ResponseWriter, r *http.Request) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}
	id, err := h.backupService.StartRestoreOperation(r.Context(), r.Body)
	if err != nil {
		if _, ok := errors.AsType[service.ErrAlreadyExists](err); ok {
			_ = WriteError(w, http.StatusConflict, err)
			return
		}
		_ = WriteError(w, http.StatusInternalServerError, err)
		return
	}
	_ = WriteJSON(w, http.StatusAccepted, id)
}

func (h BackupHandlers) GetRestoreStatus(
	w http.ResponseWriter, r *http.Request, restoreID string,
) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}
	resp, err := h.backupService.CheckRestoreOperation(r.Context(), restoreID)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			_ = WriteError(w, http.StatusNotFound, err)
			return
		}
		if errors.Is(err, service.ErrBadParams) {
			_ = WriteError(w, http.StatusBadRequest, err)
			return
		}
		_ = WriteError(w, http.StatusInternalServerError, err)
		return
	}
	_ = WriteJSON(w, http.StatusOK, resp)
}

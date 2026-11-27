package handlers

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"github.com/Grivvus/ym/internal/api"
	"github.com/Grivvus/ym/internal/service"
)

type AlbumHandlers struct {
	albumService service.AlbumService
	authService  service.AuthService
	logger       *slog.Logger
}

func (h AlbumHandlers) CreateAlbum(w http.ResponseWriter, r *http.Request) {
	params, fileHeader, err := h.parsePostForm(r)
	if err != nil {
		MustWriteError(w, http.StatusBadRequest, err, h.logger)
		return
	}
	albumResponse, err := h.albumService.Create(r.Context(), params, fileHeader)
	if err != nil {
		if _, ok := errors.AsType[service.ErrAlreadyExists](err); ok {
			MustWriteError(w, http.StatusConflict, fmt.Errorf(
				"%w: this artist already has album with this name", err,
			), h.logger)
			return
		}
		MustWriteError(
			w, http.StatusInternalServerError,
			fmt.Errorf("can't create album, cause: %w ", err), h.logger,
		)
		return
	}
	err = WriteJSON(w, http.StatusCreated, albumResponse)
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) GetAlbum(w http.ResponseWriter, r *http.Request, albumId int32) {
	albumResp, err := h.albumService.Get(r.Context(), albumId)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(w, http.StatusNotFound, fmt.Errorf("can't find album with this id: %w", err), h.logger)
		} else {
			MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		}
		return
	}
	err = WriteJSON(w, http.StatusOK, albumResp)
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) UpdateAlbum(w http.ResponseWriter, r *http.Request, albumId int32) {
	if !requireSuperuser(w, r, h.authService, h.logger) {
		return
	}

	var update api.AlbumUpdateRequest
	if err := json.UnmarshalRead(r.Body, &update); err != nil {
		MustWriteError(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err), h.logger)
		return
	}

	albumResp, err := h.albumService.Update(r.Context(), albumId, update)
	if err != nil {
		if errors.Is(err, service.ErrBadParams) {
			MustWriteError(w, http.StatusBadRequest, err, h.logger)
			return
		}
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(w, http.StatusNotFound, err, h.logger)
			return
		}
		if _, ok := errors.AsType[service.ErrAlreadyExists](err); ok {
			MustWriteError(w, http.StatusConflict, err, h.logger)
			return
		}
		MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		return
	}

	err = WriteJSON(w, http.StatusOK, albumResp)
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) DeleteAlbum(w http.ResponseWriter, r *http.Request, albumId int32) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}

	albumResp, err := h.albumService.Delete(r.Context(), albumId)
	if err != nil {
		MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		return
	}
	err = WriteJSON(w, http.StatusOK, albumResp)
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) DeleteTrackFromAlbum(
	w http.ResponseWriter, r *http.Request, albumId int32, trackId int32,
) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}
	err := h.albumService.DeleteTrack(r.Context(), albumId, trackId)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(w, http.StatusNotFound, err, h.logger)
			return
		}
		MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h AlbumHandlers) PutTrackToAlbum(
	w http.ResponseWriter, r *http.Request, albumId int32, trackId int32,
) {
	ok := requireSuperuser(w, r, h.authService, h.logger)
	if !ok {
		return
	}
	err := h.albumService.EnsureTrack(r.Context(), albumId, trackId)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(w, http.StatusNotFound, err, h.logger)
			return
		}
		MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h AlbumHandlers) DeleteAlbumCover(w http.ResponseWriter, r *http.Request, albumId int32) {
	err := h.albumService.DeleteCover(r.Context(), albumId)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(w, http.StatusNotFound, err, h.logger)
			return
		} else if errors.Is(err, service.ErrBadParams) {
			MustWriteError(w, http.StatusBadRequest, err, h.logger)
			return
		}
		MustWriteError(
			w, http.StatusInternalServerError,
			fmt.Errorf("can't delete cover: %w", err), h.logger,
		)
		return
	}
	err = WriteJSON(w, http.StatusOK, api.AlbumCoverResponse{AlbumId: albumId})
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) GetAlbumCover(w http.ResponseWriter, r *http.Request, albumId int32) {
	w.Header().Set("Content-Type", "image/webp")
	bimage, err := h.albumService.GetCover(r.Context(), albumId)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(
				w, http.StatusNotFound,
				fmt.Errorf("no album with this id was found: %w", err), h.logger,
			)
		} else {
			MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		}
		return
	}

	_, err = w.Write(bimage)
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) UploadAlbumCover(w http.ResponseWriter, r *http.Request, albumId int32) {
	err := h.albumService.UploadCover(r.Context(), albumId, r.Body)
	if err != nil {
		if _, ok := errors.AsType[service.ErrNotFound](err); ok {
			MustWriteError(
				w, http.StatusNotFound,
				fmt.Errorf("no album with this id was found"), h.logger,
			)
		} else if errors.Is(err, service.ErrBadParams) {
			MustWriteError(w, http.StatusBadRequest, err, h.logger)
		} else {
			MustWriteError(w, http.StatusInternalServerError, err, h.logger)
		}
		return
	}
	err = WriteJSON(w, http.StatusCreated, api.AlbumCoverResponse{AlbumId: albumId})
	if err != nil {
		h.logger.Error("can't encode response", "err", err)
	}
}

func (h AlbumHandlers) parsePostForm(
	r *http.Request,
) (service.AlbumCreateParams, *multipart.FileHeader, error) {
	_, fileHeader, _ := r.FormFile("album_cover")
	artist := r.FormValue("artist_id")
	name := r.FormValue("album_name")
	year := r.FormValue("release_year")
	date := r.FormValue("release_full_date")
	if name == "" || artist == "" {
		return service.AlbumCreateParams{}, nil, fmt.Errorf("form fields are not set or empty")
	}
	artistID, err := strconv.Atoi(artist)
	if err != nil {
		return service.AlbumCreateParams{}, nil, fmt.Errorf("artist_id must be int")
	}
	var params = service.AlbumCreateParams{
		ArtistID: int32(artistID),
		Name:     name,
	}
	if year == "" {
		params.ReleaseYear = nil
	} else {
		yearNum, err := strconv.ParseInt(year, 10, 32)
		if err != nil {
			return service.AlbumCreateParams{}, nil, fmt.Errorf("year must be integer")
		}
		i32 := int32(yearNum)
		params.ReleaseYear = &i32
	}
	if date == "" {
		params.ReleaseDate = nil
	} else {
		dt, err := time.Parse(time.RFC3339, date)
		if err != nil {
			return service.AlbumCreateParams{}, nil, fmt.Errorf("invalid date format, expected RFC3339")
		}
		params.ReleaseDate = &dt
	}
	return params, fileHeader, nil
}

package handler

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"

	"go_kanban_service/internal/apperr"
	"go_kanban_service/internal/config"
	"go_kanban_service/internal/helper"
	"go_kanban_service/internal/service"
)

// uploadedFile — файл из multipart-формы, уже лежащий в MinIO.
type uploadedFile struct {
	Filename    string
	StorageKey  string
	ContentType string
	SizeBytes   int64
}

const (
	maxAttachmentSizeBytes      = 100 << 20 // 100 МБ
	maxAttachmentMultipartBytes = maxAttachmentSizeBytes + (5 << 20)
	multipartMemoryLimitBytes   = 16 << 20
	attachmentIOTimeout         = 5 * time.Minute
)

func extendAttachmentDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(attachmentIOTimeout)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
}

// receiveAttachmentFile читает поле `file` и кладёт объект в MinIO под cardID.
// Ошибку сам пишет в ответ и возвращает nil.
func receiveAttachmentFile(w http.ResponseWriter, r *http.Request, minioSvc service.MinioServiceInterface, cfg *config.Config, cardID int64) *uploadedFile {
	extendAttachmentDeadlines(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentMultipartBytes)
	if err := r.ParseMultipartForm(multipartMemoryLimitBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			helper.WriteError(w, apperr.New(apperr.CodeFileTooLarge, "file too large"))
			return nil
		}
		helper.WriteError(w, apperr.New(apperr.CodeFileNotProvided, "file not provided"))
		return nil
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		helper.WriteError(w, apperr.New(apperr.CodeFileNotProvided, "file not provided"))
		return nil
	}
	defer file.Close()

	if header.Size > maxAttachmentSizeBytes {
		helper.WriteError(w, apperr.New(apperr.CodeFileTooLarge, "file too large"))
		return nil
	}

	// Ключ объекта НЕ должен содержать исходное имя файла: MinIO хранит объекты
	// как файлы, а сегмент пути в ФС ограничен 255 байтами. Имя >218 символов
	// раньше падало с "Object name contains unsupported characters" → 500.
	// Уникальность даёт uuid, расширение сохраняем для content-type/preview.
	// Читаемое имя живёт в БД (Filename) и отдаётся в Content-Disposition.
	ext := filepath.Ext(header.Filename)
	if len(ext) > 16 { // защита от патологического "расширения"
		ext = ""
	}
	objectName := fmt.Sprintf("%d/%s%s", cardID, uuid.New().String(), ext)

	contentType := header.Header.Get("Content-Type")
	if err := minioSvc.UploadFile(r.Context(), cfg.MinioBucket, objectName, file, header.Size, contentType); err != nil {
		helper.WriteError(w, err)
		return nil
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	return &uploadedFile{
		Filename:    header.Filename,
		StorageKey:  objectName,
		ContentType: contentType,
		SizeBytes:   header.Size,
	}
}

// discardUploadedFile убирает объект из MinIO, если запись в БД не удалась.
func discardUploadedFile(r *http.Request, minioSvc service.MinioServiceInterface, cfg *config.Config, storageKey string) {
	if err := minioSvc.DeleteObject(r.Context(), cfg.MinioBucket, storageKey); err != nil {
		slog.WarnContext(r.Context(), "failed to cleanup uploaded attachment after database error", "storage_key", storageKey, "error", err)
	}
}

// serveAttachmentFile отдаёт объект из MinIO: inline для превью, иначе на скачивание.
func serveAttachmentFile(w http.ResponseWriter, r *http.Request, minioSvc service.MinioServiceInterface, cfg *config.Config, storageKey, filename, contentType string, inline bool) {
	extendAttachmentDeadlines(w)
	obj, err := minioSvc.GetObject(r.Context(), cfg.MinioBucket, storageKey)
	if err != nil {
		helper.WriteError(w, attachmentObjectError(err))
		return
	}
	defer obj.Close()

	// GetObject ленивый: нет объекта и обрыв MinIO видны только на Stat/Read.
	// Stat до заголовков, иначе клиент получает 200 с пустым телом.
	info, err := obj.Stat()
	if err != nil {
		helper.WriteError(w, attachmentObjectError(err))
		return
	}

	if inline {
		w.Header().Set("Content-Disposition", "inline")
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	copyAttachment(w, r, obj, storageKey)
}

// copyAttachment рвёт соединение, если поток оборвался после заголовков.
// Обычный return дописал бы ответ как успешный, и клиент сохранил обрезок.
func copyAttachment(w http.ResponseWriter, r *http.Request, body io.Reader, storageKey string) {
	if _, err := io.Copy(w, body); err != nil {
		slog.WarnContext(r.Context(), "failed to stream attachment", "storage_key", storageKey, "error", err)
		panic(http.ErrAbortHandler)
	}
}

func attachmentObjectError(err error) *apperr.Error {
	var resp minio.ErrorResponse
	if errors.As(err, &resp) && resp.Code == minio.NoSuchKey {
		return apperr.New(apperr.CodeFileNotFoundOnDisk, "file not found on disk")
	}
	return &apperr.Error{
		Code:    apperr.CodeStorageUnavailable,
		Message: "storage unavailable",
		Err:     err,
	}
}

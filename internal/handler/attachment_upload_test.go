package handler

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"

	"go_kanban_service/internal/apperr"
	"go_kanban_service/internal/helper"
)

func TestAttachmentObjectError(t *testing.T) {
	missing := httptest.NewRecorder()
	helper.WriteError(missing, attachmentObjectError(minio.ErrorResponse{Code: minio.NoSuchKey}))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("нет объекта: статус %d, нужен 404", missing.Code)
	}

	down := httptest.NewRecorder()
	helper.WriteError(down, attachmentObjectError(errors.New("connection refused")))
	if down.Code != http.StatusBadGateway {
		t.Fatalf("хранилище недоступно: статус %d, нужен 502", down.Code)
	}
	if !strings.Contains(down.Body.String(), string(apperr.CodeStorageUnavailable)) {
		t.Fatalf("тело 502: %s", down.Body.String())
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestCopyAttachmentAborts(t *testing.T) {
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("обрыв потока должен рвать ответ")
		}
	}()
	copyAttachment(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), failReader{}, "k")
	t.Fatal("обрыв потока должен рвать ответ")
}

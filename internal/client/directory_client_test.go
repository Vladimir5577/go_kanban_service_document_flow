package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go_kanban_service/internal/config"
	"go_kanban_service/internal/model"
)

func TestDirectoryClientFetchUsersByIDs_ChunksAndSanitizes(t *testing.T) {
	var seenBatches [][]int64
	var seenToken string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		seenToken = r.Header.Get("X-Service-Token")

		parts := strings.Split(r.URL.Query().Get("ids"), ",")
		batch := make([]int64, 0, len(parts))
		users := make([]model.User, 0, len(parts))
		for _, p := range parts {
			id, err := strconv.ParseInt(p, 10, 64)
			if err != nil {
				t.Errorf("invalid id %q", p)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			batch = append(batch, id)
			thumb := "/media/preview/thumb/" + p
			users = append(users, model.User{
				ID:                 id,
				Login:              "u" + p,
				Lastname:           "Иванов",
				Firstname:          "Иван",
				AvatarThumbnailURL: &thumb,
				Deleted:            id == 2,
			})
		}
		seenBatches = append(seenBatches, batch)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"users": users})
	}))
	defer srv.Close()

	c := NewDirectoryClient(&config.Config{
		DirectoryServiceURL:   srv.URL,
		DirectoryServiceToken: "secret-token",
		DirectoryTimeout:      2 * time.Second,
	})

	// 505 уникальных положительных ID + мусор (0, -5, дубли) → должно уйти 2 чанка: 500 и 5.
	input := []int64{0, -5, 1, 2, 1}
	for id := int64(3); id <= 505; id++ {
		input = append(input, id)
	}

	got, err := c.FetchUsersByIDs(context.Background(), input)
	if err != nil {
		t.Fatalf("FetchUsersByIDs error: %v", err)
	}
	if seenToken != "secret-token" {
		t.Fatalf("token = %q, want secret-token", seenToken)
	}
	if len(seenBatches) != 2 || len(seenBatches[0]) != 500 || len(seenBatches[1]) != 5 {
		t.Fatalf("batches = [%d, ...], want [500, 5]", len(seenBatches))
	}
	if len(got) != 505 {
		t.Fatalf("len(got) = %d, want 505", len(got))
	}
	if !got[1].Deleted {
		t.Fatalf("expected user 2 to have Deleted=true")
	}
	if got[0].AvatarThumbnailURL == nil || *got[0].AvatarThumbnailURL != "/media/preview/thumb/1" {
		t.Fatalf("unexpected AvatarThumbnailURL: %v", got[0].AvatarThumbnailURL)
	}
}

func TestDirectoryClientFetchUsersByIDs_ErrorOnNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"internal_error"}}`))
	}))
	defer srv.Close()

	c := NewDirectoryClient(&config.Config{
		DirectoryServiceURL:   srv.URL,
		DirectoryServiceToken: "secret-token",
		DirectoryTimeout:      2 * time.Second,
	})

	_, err := c.FetchUsersByIDs(context.Background(), []int64{1, 2})
	if err == nil {
		t.Fatal("expected error on 500 response")
	}
}

func TestDirectoryClientFetchUsersByIDs_EmptyOrInvalidIDsSkipsHTTP(t *testing.T) {
	c := NewDirectoryClient(&config.Config{}) // даже без URL/токена пустой список не должен падать
	got, err := c.FetchUsersByIDs(context.Background(), []int64{0, -1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}

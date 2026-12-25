package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go_kanban_service/internal/config"
	"go_kanban_service/internal/model"
)

// directoryMaxIDs соответствует лимиту maxIDs в go_directory_document_flow.
const directoryMaxIDs = 500

type DirectoryClientInterface interface {
	FetchUsersByIDs(ctx context.Context, ids []int64) ([]model.User, error)
}

type DirectoryClient struct {
	client  *http.Client
	baseURL string
	token   string
}

func NewDirectoryClient(cfg *config.Config) *DirectoryClient {
	timeout := cfg.DirectoryTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	return &DirectoryClient{
		client: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
		baseURL: strings.TrimRight(cfg.DirectoryServiceURL, "/"),
		token:   cfg.DirectoryServiceToken,
	}
}

type directoryUsersResponse struct {
	Users []model.User `json:"users"`
}

// FetchUsersByIDs запрашивает пользователей из go_directory_document_flow батчами до 500 ID.
// Невалидные (<= 0) и повторяющиеся ID отбрасываются до отправки.
func (c *DirectoryClient) FetchUsersByIDs(ctx context.Context, ids []int64) ([]model.User, error) {
	uniqueIDs := sanitizePositiveUniqueIDs(ids)
	if len(uniqueIDs) == 0 {
		return nil, nil
	}
	if c.baseURL == "" || c.token == "" {
		return nil, fmt.Errorf("directory service credentials not configured")
	}

	result := make([]model.User, 0, len(uniqueIDs))
	for start := 0; start < len(uniqueIDs); start += directoryMaxIDs {
		end := start + directoryMaxIDs
		if end > len(uniqueIDs) {
			end = len(uniqueIDs)
		}

		chunk, err := c.fetchChunk(ctx, uniqueIDs[start:end])
		if err != nil {
			return nil, err
		}
		result = append(result, chunk...)
	}

	return result, nil
}

func (c *DirectoryClient) fetchChunk(ctx context.Context, ids []int64) ([]model.User, error) {
	strIDs := make([]string, len(ids))
	for i, id := range ids {
		strIDs[i] = strconv.FormatInt(id, 10)
	}

	url := fmt.Sprintf("%s/users?ids=%s", c.baseURL, strings.Join(strIDs, ","))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create directory request: %w", err)
	}

	req.Header.Set("X-Service-Token", c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("directory request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("directory API returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}

	var decoded directoryUsersResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode directory response: %w", err)
	}

	return decoded.Users, nil
}

func sanitizePositiveUniqueIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

package repository

import (
	"context"
	"log/slog"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"

	"go_kanban_service/internal/apperr"
	"go_kanban_service/internal/client"
	"go_kanban_service/internal/helper"
	"go_kanban_service/internal/model"
)

type UserRepositoryInterface interface {
	LoginCheck(ctx context.Context) (*model.User, error)
	// GetUsersByIDs — мягкое чтение для отображения (доска, карточка, история, комментарии):
	// при сбое go_directory логирует ошибку и возвращает уже закэшированных пользователей.
	GetUsersByIDs(ctx context.Context, ids []int64) ([]model.User, error)
	// GetUsersByIDsStrict — строгое чтение для валидации записи и списка коллаборантов:
	// при сбое go_directory возвращает apperr.CodeDirectoryUnavailable (503).
	GetUsersByIDsStrict(ctx context.Context, ids []int64) ([]model.User, error)
}

type userCacheEntry struct {
	user      model.User
	expiresAt time.Time
}

type userCacheClock interface {
	Now() time.Time
}

type UserRepository struct {
	dirClient client.DirectoryClientInterface
	cache     *lru.Cache[int64, userCacheEntry]
	ttl       time.Duration
	clock     userCacheClock
}

func NewUserRepository(
	dirClient client.DirectoryClientInterface,
	cacheTTL time.Duration,
	cacheMaxSize int,
	clk userCacheClock,
) *UserRepository {
	if clk == nil {
		clk = helper.NewClock()
	}

	var cache *lru.Cache[int64, userCacheEntry]
	if cacheTTL > 0 {
		if cacheMaxSize <= 0 {
			cacheMaxSize = 10000
		}
		// lru.New возвращает ошибку только при size <= 0, что выше исключено.
		cache, _ = lru.New[int64, userCacheEntry](cacheMaxSize)
	}

	return &UserRepository{
		dirClient: dirClient,
		cache:     cache,
		ttl:       cacheTTL,
		clock:     clk,
	}
}

func (r *UserRepository) LoginCheck(_ context.Context) (*model.User, error) {
	return &model.User{}, nil
}

func (r *UserRepository) GetUsersByIDs(ctx context.Context, ids []int64) ([]model.User, error) {
	return r.getUsers(ctx, ids, false)
}

func (r *UserRepository) GetUsersByIDsStrict(ctx context.Context, ids []int64) ([]model.User, error) {
	return r.getUsers(ctx, ids, true)
}

func (r *UserRepository) getUsers(ctx context.Context, ids []int64, strict bool) ([]model.User, error) {
	uniqueIDs := uniquePositiveUserIDs(ids)
	if len(uniqueIDs) == 0 {
		return nil, nil
	}

	now := r.clock.Now()
	users := make([]model.User, 0, len(uniqueIDs))
	var missingIDs []int64

	if r.cache != nil {
		for _, id := range uniqueIDs {
			if entry, ok := r.cache.Get(id); ok && now.Before(entry.expiresAt) {
				users = append(users, entry.user)
				continue
			}
			missingIDs = append(missingIDs, id)
		}
	} else {
		missingIDs = uniqueIDs
	}

	if len(missingIDs) == 0 {
		return users, nil
	}

	if r.dirClient == nil {
		if strict {
			return nil, &apperr.Error{
				Code:    apperr.CodeDirectoryUnavailable,
				Message: "directory service is not configured",
			}
		}
		return users, nil
	}

	fetchedUsers, err := r.dirClient.FetchUsersByIDs(ctx, missingIDs)
	if err != nil {
		slog.Error("Не удалось загрузить пользователей из go_directory", "missing_count", len(missingIDs), "error", err)
		if strict {
			return nil, &apperr.Error{
				Code:    apperr.CodeDirectoryUnavailable,
				Message: "directory service unavailable",
				Err:     err,
			}
		}
		return users, nil
	}

	if r.cache != nil && len(fetchedUsers) > 0 {
		expiresAt := r.clock.Now().Add(r.ttl)
		for _, u := range fetchedUsers {
			r.cache.Add(u.ID, userCacheEntry{
				user:      u,
				expiresAt: expiresAt,
			})
		}
	}

	users = append(users, fetchedUsers...)
	return users, nil
}

func uniquePositiveUserIDs(ids []int64) []int64 {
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

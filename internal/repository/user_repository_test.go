package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"go_kanban_service/internal/apperr"
	"go_kanban_service/internal/model"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

type fakeDirectoryClient struct {
	calls [][]int64
	users map[int64]model.User
	err   error
}

func (f *fakeDirectoryClient) FetchUsersByIDs(_ context.Context, ids []int64) ([]model.User, error) {
	cp := append([]int64(nil), ids...)
	f.calls = append(f.calls, cp)
	if f.err != nil {
		return nil, f.err
	}
	out := make([]model.User, 0, len(ids))
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func TestUserRepository_CacheHitAndTTLExpiry(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	dir := &fakeDirectoryClient{
		users: map[int64]model.User{
			7: {ID: 7, Login: "ivanov", Lastname: "Иванов", Firstname: "Иван"},
			9: {ID: 9, Login: "petrov", Lastname: "Петров", Firstname: "Пётр"},
		},
	}

	repo := NewUserRepository(dir, 24*time.Hour, 100, clk)

	// 1. Первый вызов — промах, дубли схлопнуты до [7, 9].
	got, err := repo.GetUsersByIDs(context.Background(), []int64{7, 7, 9, 0, -1})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got) != 2 || len(dir.calls) != 1 || len(dir.calls[0]) != 2 {
		t.Fatalf("got=%d calls=%v", len(got), dir.calls)
	}

	// 2. Через 23 часа — оба из кэша, в directory не ходим.
	clk.now = clk.now.Add(23 * time.Hour)
	got, err = repo.GetUsersByIDs(context.Background(), []int64{9, 7})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got) != 2 || len(dir.calls) != 1 {
		t.Fatalf("expected cache hit, calls=%v", dir.calls)
	}

	// 3. После 24 часов — протухло, идём заново и получаем обновлённую фамилию.
	dir.users[7] = model.User{ID: 7, Login: "ivanov", Lastname: "Сидоров", Firstname: "Иван"}
	clk.now = clk.now.Add(2 * time.Hour)
	got, err = repo.GetUsersByIDs(context.Background(), []int64{7})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(dir.calls) != 2 || len(got) != 1 || got[0].Lastname != "Сидоров" {
		t.Fatalf("expected refreshed user, got=%+v calls=%v", got, dir.calls)
	}
}

func TestUserRepository_NotFoundIsNotCached(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	dir := &fakeDirectoryClient{users: map[int64]model.User{}}
	repo := NewUserRepository(dir, 24*time.Hour, 100, clk)

	got, err := repo.GetUsersByIDsStrict(context.Background(), []int64{501})
	if err != nil || len(got) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}

	// Появился новый пользователь — должен сразу находиться, без ожидания 24h.
	dir.users[501] = model.User{ID: 501, Login: "newbie", Lastname: "Новичков", Firstname: "Олег"}
	got, err = repo.GetUsersByIDsStrict(context.Background(), []int64{501})
	if err != nil || len(got) != 1 || got[0].ID != 501 {
		t.Fatalf("expected newly created user immediately, got=%v err=%v", got, err)
	}
}

func TestUserRepository_DirectoryFailureSoftVsStrict(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	dir := &fakeDirectoryClient{
		users: map[int64]model.User{
			1: {ID: 1, Login: "one", Lastname: "Первый", Firstname: "А"},
		},
	}
	repo := NewUserRepository(dir, 24*time.Hour, 100, clk)

	// Прогреваем кэш для #1.
	if _, err := repo.GetUsersByIDs(context.Background(), []int64{1}); err != nil {
		t.Fatal(err)
	}

	// Справочник упал.
	dir.err = errors.New("connection refused")

	// Мягкое чтение: отдаёт кэшированного #1 без ошибки (для #2 данных нет).
	got, err := repo.GetUsersByIDs(context.Background(), []int64{1, 2})
	if err != nil {
		t.Fatalf("soft mode should not fail: %v", err)
	}
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("soft mode got=%+v, want only cached user 1", got)
	}

	// Строгое чтение: возвращает CodeDirectoryUnavailable (503).
	_, err = repo.GetUsersByIDsStrict(context.Background(), []int64{1, 2})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeDirectoryUnavailable {
		t.Fatalf("strict mode err=%v, want CodeDirectoryUnavailable", err)
	}

	// После восстановления справочника #2 нормально загружается (ошибка не закэширована).
	dir.err = nil
	dir.users[2] = model.User{ID: 2, Login: "two", Lastname: "Второй", Firstname: "Б"}
	got, err = repo.GetUsersByIDsStrict(context.Background(), []int64{2})
	if err != nil || len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("after recovery got=%v err=%v", got, err)
	}
}

func TestUserRepository_TTLZeroDisablesCache(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	dir := &fakeDirectoryClient{
		users: map[int64]model.User{1: {ID: 1, Login: "u1"}},
	}
	repo := NewUserRepository(dir, 0, 100, clk)

	_, _ = repo.GetUsersByIDs(context.Background(), []int64{1})
	_, _ = repo.GetUsersByIDs(context.Background(), []int64{1})
	if len(dir.calls) != 2 {
		t.Fatalf("expected 2 directory calls when TTL=0, got %d", len(dir.calls))
	}
}

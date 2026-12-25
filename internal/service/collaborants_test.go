package service

import (
	"testing"

	"go_kanban_service/internal/model"
)

func TestFilterAndPageCollaborants(t *testing.T) {
	pat := "Сергеевич"
	users := []model.User{
		{ID: 3, Login: "sidorov", Lastname: "Сидоров", Firstname: "Пётр"},
		{ID: 1, Login: "ivanov_a", Lastname: "Иванов", Firstname: "Алексей", Patronymic: &pat},
		{ID: 2, Login: "fired", Lastname: "Алексеев", Firstname: "Удалённый", Deleted: true},
		{ID: 4, Login: "ivanov_b", Lastname: "Иванов", Firstname: "Борис"},
	}

	// Без поиска: удалённый отброшен, отсортировано по фамилии, имени, id.
	page, total := filterAndPageCollaborants(users, "", 0, 2)
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	if len(page) != 2 || page[0].ID != 1 || page[1].ID != 4 {
		t.Fatalf("page = %+v, want IDs [1, 4]", page)
	}

	// Вторая страница.
	page, total = filterAndPageCollaborants(users, "", 2, 2)
	if total != 3 || len(page) != 1 || page[0].ID != 3 {
		t.Fatalf("page2 = %+v total=%d, want [3] / 3", page, total)
	}

	// Регистронезависимый поиск по отчеству на кириллице.
	page, total = filterAndPageCollaborants(users, "сергеев", 0, 10)
	if total != 1 || len(page) != 1 || page[0].ID != 1 {
		t.Fatalf("patronymic search = %+v total=%d", page, total)
	}

	// Поиск по логину.
	page, total = filterAndPageCollaborants(users, "SIDOR", 0, 10)
	if total != 1 || len(page) != 1 || page[0].ID != 3 {
		t.Fatalf("login search = %+v total=%d", page, total)
	}
}

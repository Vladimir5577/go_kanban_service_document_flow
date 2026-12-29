package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"go_kanban_service/internal/apperr"
	"go_kanban_service/internal/dto"
	"go_kanban_service/internal/middleware"
	"go_kanban_service/internal/model"
	"go_kanban_service/internal/repository"
)

type boardLookupRepo struct {
	repository.BoardRepositoryInterface
	repository.ProjectRepositoryInterface
	repository.ColumnRepositoryInterface
	repository.LabelRepositoryInterface
	board     *model.Board
	err       error
	boardID   int64
	projectID int64
}

func (r *boardLookupRepo) GetBoard(_ context.Context, id int64) (*model.Board, error) {
	r.boardID = id
	return r.board, r.err
}

func (r *boardLookupRepo) GetProject(_ context.Context, id int64) (*model.Project, error) {
	r.projectID = id
	return &model.Project{ID: id, OwnerID: 7}, nil
}

func (r *boardLookupRepo) GetColumnsByBoard(context.Context, int64) ([]model.Column, error) {
	return nil, nil
}

func (r *boardLookupRepo) CreateColumn(_ context.Context, _ int64, column *model.Column) (*model.Column, error) {
	return column, nil
}

func (r *boardLookupRepo) GetLabels(context.Context, int64) ([]model.Label, error) {
	return nil, nil
}

func TestBoardLookup(t *testing.T) {
	dbErr := errors.New("database unavailable")
	ctx := context.WithValue(t.Context(), middleware.UserContextKey, middleware.UserClaims{ID: 7})
	for _, tc := range []struct {
		name  string
		board *model.Board
		err   error
	}{
		{"same project", &model.Board{ID: 23, KanbanProjectID: 11}, nil},
		{"different project", &model.Board{ID: 23, KanbanProjectID: 12}, nil},
		{"missing", nil, pgx.ErrNoRows},
		{"database error", nil, dbErr},
	} {
		for _, service := range []string{"board", "column", "label"} {
			t.Run(service+"/"+tc.name, func(t *testing.T) {
				repo := &boardLookupRepo{board: tc.board, err: tc.err}
				perm := NewPermissionService(nil, repo, nil)
				var err error
				switch service {
				case "board":
					svc := BoardService{repo: repo, permSvc: perm}
					_, err = svc.UpdateBoard(ctx, 11, 23, dto.UpdateBoardRequest{})
				case "column":
					svc := NewColumnService(repo, perm, repo)
					_, err = svc.CreateColumn(ctx, 11, 23, dto.CreateColumnRequest{Title: "New"})
				case "label":
					svc := NewLabelService(repo, perm, repo, nil)
					_, err = svc.GetLabels(ctx, 11, 23)
				}
				if repo.boardID != 23 {
					t.Fatalf("queried board %d, want 23", repo.boardID)
				}
				if tc.board != nil && tc.board.KanbanProjectID == 11 {
					if err != nil || repo.projectID != 11 {
						t.Fatalf("permission project = %d, err = %v", repo.projectID, err)
					}
					return
				}
				if repo.projectID != 0 {
					t.Fatalf("permission checked before resolving board")
				}
				if tc.err == dbErr {
					if !errors.Is(err, dbErr) {
						t.Fatalf("err = %v, want database error", err)
					}
					return
				}
				var appErr *apperr.Error
				if !errors.As(err, &appErr) || appErr.Code != apperr.CodeBoardNotFound {
					t.Fatalf("err = %v, want %s", err, apperr.CodeBoardNotFound)
				}
			})
		}
	}
}

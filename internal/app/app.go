package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go_kanban_service/internal/client"
	"go_kanban_service/internal/config"
	"go_kanban_service/internal/handler"
	"go_kanban_service/internal/messaging/events"
	"go_kanban_service/internal/middleware"
	"go_kanban_service/internal/repository"
	"go_kanban_service/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	router    *chi.Mux
	cfg       *config.Config
	publisher *events.Publisher
}

type Handlers struct {
	User              *handler.UserHandler
	Project           *handler.ProjectHandler
	Attachment        *handler.AttachmentHandler
	CommentAttachment *handler.CommentAttachmentHandler
	Board             *handler.BoardHandler
	Card              *handler.CardHandler
	Column            *handler.ColumnHandler
	Comment           *handler.CommentHandler
	Label             *handler.LabelHandler
	ProjectFolder     *handler.ProjectFolderHandler
	ProjectMember     *handler.ProjectMemberHandler
	History           *handler.HistoryHandler
	Time              *handler.TimeHandler
}

func NewApp(cfg *config.Config, db *pgxpool.Pool) (*App, error) {
	authMw, err := middleware.NewAuthMiddleware(cfg.JWTPublicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to init auth middleware: %w", err)
	}

	minioSvc, err := service.NewMinioService(
		cfg.MinioEndpoint,
		cfg.MinioAccessKeyID,
		cfg.MinioSecretAccessKey,
		cfg.MinioUseSSL,
		cfg.MinioBucket,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to init minio service: %w", err)
	}

	projectRepo := repository.NewProjectRepository(db)
	projectMemberRepo := repository.NewProjectMemberRepository(db)

	permSvc := service.NewPermissionService(db, projectRepo, projectMemberRepo)

	directoryClient := client.NewDirectoryClient(cfg)

	userRepo := repository.NewUserRepository(directoryClient, cfg.UserCacheTTL, cfg.UserCacheMaxSize, cfg.Clock)
	userSvc := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userSvc)

	attachmentRepo := repository.NewAttachmentRepository(db)
	commentAttachmentRepo := repository.NewCommentAttachmentRepository(db)
	commentRepo := repository.NewCommentRepository(db)
	commentReadRepo := repository.NewCommentReadRepository(db)
	labelRepo := repository.NewLabelRepository(db)

	boardRepo := repository.NewBoardRepository(db)
	columnRepo := repository.NewColumnRepository(db)

	cardRepo := repository.NewCardRepository(db)
	realtimePublisher := service.NewKanbanRealtimePublisher(
		cfg.MercureURL,
		cfg.MercureJWTSecret,
		cardRepo,
		columnRepo,
		commentRepo,
		labelRepo,
		userRepo,
		cfg,
	)

	notificationPublisher := events.NewPublisher(cfg)

	kanbanNotificationSvc := service.NewKanbanNotificationService(
		notificationPublisher,
		projectMemberRepo,
		cardRepo,
		userRepo,
		boardRepo,
		columnRepo,
	)

	commentSvc := service.NewCommentService(commentRepo, commentReadRepo, commentAttachmentRepo, permSvc, userRepo, realtimePublisher, kanbanNotificationSvc, cfg)
	commentHandler := handler.NewCommentHandler(commentSvc, cfg)

	attachmentSvc := service.NewAttachmentService(attachmentRepo, permSvc, userRepo)
	attachmentHandler := handler.NewAttachmentHandler(attachmentSvc, minioSvc, cfg)

	commentAttachmentSvc := service.NewCommentAttachmentService(commentAttachmentRepo, commentSvc)
	commentAttachmentHandler := handler.NewCommentAttachmentHandler(commentAttachmentSvc, minioSvc, cfg)

	cardSvc := service.NewCardService(cardRepo, permSvc, minioSvc, commentRepo, commentReadRepo, attachmentRepo, commentAttachmentRepo, labelRepo, userRepo, columnRepo, boardRepo, projectMemberRepo, realtimePublisher, kanbanNotificationSvc, cfg)
	cardHandler := handler.NewCardHandler(cardSvc)

	columnSvc := service.NewColumnService(columnRepo, permSvc, boardRepo)
	columnHandler := handler.NewColumnHandler(columnSvc)

	timeSvc := service.NewTimeService(cardRepo, permSvc, realtimePublisher, kanbanNotificationSvc)
	timeHandler := handler.NewTimeHandler(timeSvc)

	labelSvc := service.NewLabelService(labelRepo, permSvc, boardRepo, realtimePublisher)
	labelHandler := handler.NewLabelHandler(labelSvc)

	historyRepo := repository.NewHistoryRepository(db)
	historySvc := service.NewHistoryService(historyRepo, projectMemberRepo, userRepo, permSvc, realtimePublisher, cardRepo, columnRepo)
	historyHandler := handler.NewHistoryHandler(historySvc)
	attachmentSvc.History = historySvc
	commentAttachmentSvc.History = historySvc
	cardSvc.History = historySvc
	columnSvc.History = historySvc
	commentSvc.History = historySvc
	labelSvc.History = historySvc
	timeSvc.History = historySvc

	projectFolderRepo := repository.NewProjectFolderRepository(db)
	projectFolderSvc := service.NewProjectFolderService(projectFolderRepo, permSvc)
	projectFolderHandler := handler.NewProjectFolderHandler(projectFolderSvc)

	projectSvc := service.NewProjectService(projectRepo, boardRepo, projectMemberRepo, projectFolderRepo, userRepo, permSvc, cfg)
	projectHandler := handler.NewProjectHandler(projectSvc)

	projectMemberSvc := service.NewProjectMemberService(projectMemberRepo, userRepo, permSvc, kanbanNotificationSvc)
	projectMemberHandler := handler.NewProjectMemberHandler(projectMemberSvc, projectSvc)

	boardSvc := service.NewBoardService(boardRepo, columnRepo, cardRepo, labelRepo, userRepo, commentRepo, permSvc, cfg)
	boardHandler := handler.NewBoardHandler(boardSvc)
	projectSvc.History = historySvc
	projectMemberSvc.History = historySvc
	boardSvc.History = historySvc

	h := Handlers{
		User:              userHandler,
		Project:           projectHandler,
		Attachment:        attachmentHandler,
		CommentAttachment: commentAttachmentHandler,
		Board:             boardHandler,
		Card:              cardHandler,
		Column:            columnHandler,
		Comment:           commentHandler,
		Label:             labelHandler,
		ProjectFolder:     projectFolderHandler,
		ProjectMember:     projectMemberHandler,
		History:           historyHandler,
		Time:              timeHandler,
	}

	r := setupRouter(h, authMw)

	return &App{
		router:    r,
		cfg:       cfg,
		publisher: notificationPublisher,
	}, nil
}

func (a *App) Run() error {
	addr := fmt.Sprintf(":%s", a.cfg.Port)

	srv := &http.Server{
		Addr:         addr,
		Handler:      a.router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 20 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Запускаем сервер в горутине
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Ошибка старта HTTP-сервера", "error", err)
			os.Exit(1)
		}
	}()

	// Ожидаем сигналы ОС для graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Получен сигнал завершения, начинаем graceful shutdown...")

	// Даем 5 секунд на завершение текущих запросов
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("ошибка при остановке сервера: %w", err)
	}

	if a.publisher != nil {
		a.publisher.Close()
	}

	slog.Info("HTTP-сервер успешно остановлен")
	return nil
}

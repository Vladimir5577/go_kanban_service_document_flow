// Package apperr определяет доменные ошибки, независимые от транспорта (HTTP).
//
// Слои repository и service возвращают эти ошибки (через errors.Is / оборачивание
// в %w), а слой handler мапит их в HTTP-статусы функцией helper.WriteError.
// Так бизнес-логика не знает про HTTP, а handler не угадывает статус по тексту.
package apperr

type ErrorCode string

const (
	CodeNotFound     ErrorCode = "not_found"
	CodeForbidden    ErrorCode = "forbidden"
	CodeUnauthorized ErrorCode = "unauthorized"
	CodeConflict     ErrorCode = "conflict"
	CodeValidation   ErrorCode = "validation_failed"

	CodeAccessDenied                ErrorCode = "access_denied"
	CodeAssigneeLimitReached        ErrorCode = "assignee_limit_reached"
	CodeAttachmentLimitReached      ErrorCode = "attachment_limit_reached"
	CodeAttachmentNotFound          ErrorCode = "attachment_not_found"
	CodeAttachmentNotPreviewable    ErrorCode = "attachment_not_previewable"
	CodeBoardCardLimitReached       ErrorCode = "board_card_limit_reached"
	CodeBoardHasCards               ErrorCode = "board_has_cards"
	CodeBoardHasNoProject           ErrorCode = "board_has_no_project"
	CodeBoardNotFound               ErrorCode = "board_not_found"
	CodeBoardTitleRequired          ErrorCode = "board_title_required"
	CodeBoardTitleTooLong           ErrorCode = "board_title_too_long"
	CodeCannotRemoveOwner           ErrorCode = "cannot_remove_owner"
	CodeCannotRemoveSelf            ErrorCode = "cannot_remove_self"
	CodeCardArchived                ErrorCode = "card_archived"
	CodeCardNotFound                ErrorCode = "card_not_found"
	CodeColumnHasCards              ErrorCode = "column_has_cards"
	CodeColumnIDAndPositionRequired ErrorCode = "column_id_and_position_required"
	CodeColumnIDAndTitleRequired    ErrorCode = "column_id_and_title_required"
	CodeColumnNameTooLong           ErrorCode = "column_name_too_long"
	CodeColumnNotFound              ErrorCode = "column_not_found"
	CodeColumnTitleRequired         ErrorCode = "column_title_required"
	CodeCommentAttachmentLimit      ErrorCode = "comment_attachment_limit_reached"
	CodeCommentAuthorOnly           ErrorCode = "comment_author_only"
	CodeCommentBodyRequired         ErrorCode = "comment_body_required"
	CodeCommentBodyTooLong          ErrorCode = "comment_body_too_long"
	CodeCommentLimitReached         ErrorCode = "comment_limit_reached"
	CodeCommentNotFound             ErrorCode = "comment_not_found"
	CodeTimeEntryNotFound           ErrorCode = "time_entry_not_found"
	CodeTimeEntryAuthorOnly         ErrorCode = "time_entry_author_only"
	CodeDescriptionInvalidType      ErrorCode = "description_invalid_type"
	CodeFileNotFoundOnDisk          ErrorCode = "file_not_found_on_disk"
	CodeFileNotProvided             ErrorCode = "file_not_provided"
	CodeFileTooLarge                ErrorCode = "file_too_large"
	CodeStorageUnavailable          ErrorCode = "storage_unavailable"
	CodeDirectoryUnavailable        ErrorCode = "directory_unavailable"
	CodeFilenameTooLong             ErrorCode = "filename_too_long"
	CodeFolderNameRequired          ErrorCode = "folder_name_required"
	CodeFolderNameTooLong           ErrorCode = "folder_name_too_long"
	CodeFolderNotFound              ErrorCode = "folder_not_found"
	CodeInsufficientPermissions     ErrorCode = "insufficient_permissions"
	CodeInvalidJSON                 ErrorCode = "invalid_json"
	CodeInvalidOrder                ErrorCode = "invalid_order"
	CodeInvalidOrderBy              ErrorCode = "invalid_order_by"
	CodeInvalidRole                 ErrorCode = "invalid_role"
	CodeInvalidRoleForUser          ErrorCode = "invalid_role_for_user"
	CodeInvalidStatus               ErrorCode = "invalid_status"
	CodeLabelNameRequired           ErrorCode = "label_name_required"
	CodeLabelNotFound               ErrorCode = "label_not_found"
	CodeMemberNotFound              ErrorCode = "member_not_found"
	CodeMembersArrayExpected        ErrorCode = "members_array_expected"
	CodeMembersListEmpty            ErrorCode = "members_list_empty"
	CodeOwnerRoleImmutable          ErrorCode = "owner_role_immutable"
	CodeProjectAccessDenied         ErrorCode = "project_access_denied"
	CodeProjectCreateFailed         ErrorCode = "project_create_failed"
	CodeProjectNameRequired         ErrorCode = "project_name_required"
	CodeProjectNameTooLong          ErrorCode = "project_name_too_long"
	CodeProjectNameTooShort         ErrorCode = "project_name_too_short"
	CodeProjectNotFound             ErrorCode = "project_not_found"
	CodeSubtaskNotFound             ErrorCode = "subtask_not_found"
	CodeSubtaskTitleRequired        ErrorCode = "subtask_title_required"
	CodeUpdateFieldsRequired        ErrorCode = "update_fields_required"
	CodeUserNotFound                ErrorCode = "user_not_found"
	CodeUserNotProjectMember        ErrorCode = "user_not_project_member"
	CodeUndoEmpty                   ErrorCode = "undo_empty"
	CodeUndoImpossible              ErrorCode = "undo_impossible"
)

type Error struct {
	Code    ErrorCode
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Err
}

func (e *Error) Is(target error) bool {
	targetErr, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Code == targetErr.Code || categoryCode(e.Code) == targetErr.Code
}

func New(code ErrorCode, msg string) *Error {
	return &Error{
		Code:    code,
		Message: msg,
	}
}

func categoryCode(code ErrorCode) ErrorCode {
	switch code {
	case CodeAttachmentNotFound,
		CodeAttachmentNotPreviewable,
		CodeBoardNotFound,
		CodeCardNotFound,
		CodeColumnNotFound,
		CodeCommentNotFound,
		CodeTimeEntryNotFound,
		CodeFileNotFoundOnDisk,
		CodeFolderNotFound,
		CodeLabelNotFound,
		CodeMemberNotFound,
		CodeProjectNotFound,
		CodeSubtaskNotFound,
		CodeUserNotFound:
		return CodeNotFound
	case CodeAccessDenied,
		CodeCommentAuthorOnly,
		CodeTimeEntryAuthorOnly,
		CodeInsufficientPermissions,
		CodeProjectAccessDenied:
		return CodeForbidden
	case CodeBoardCardLimitReached,
		CodeBoardHasCards,
		CodeCardArchived,
		CodeColumnHasCards,
		CodeCommentLimitReached,
		CodeUndoEmpty,
		CodeUndoImpossible:
		return CodeConflict
	case CodeAssigneeLimitReached,
		CodeAttachmentLimitReached,
		CodeBoardHasNoProject,
		CodeBoardTitleRequired,
		CodeBoardTitleTooLong,
		CodeCannotRemoveOwner,
		CodeCannotRemoveSelf,
		CodeColumnIDAndPositionRequired,
		CodeColumnIDAndTitleRequired,
		CodeColumnNameTooLong,
		CodeColumnTitleRequired,
		CodeCommentAttachmentLimit,
		CodeCommentBodyRequired,
		CodeCommentBodyTooLong,
		CodeDescriptionInvalidType,
		CodeFileNotProvided,
		CodeFileTooLarge,
		CodeFilenameTooLong,
		CodeFolderNameRequired,
		CodeFolderNameTooLong,
		CodeInvalidJSON,
		CodeInvalidOrder,
		CodeInvalidOrderBy,
		CodeInvalidRole,
		CodeInvalidRoleForUser,
		CodeInvalidStatus,
		CodeLabelNameRequired,
		CodeMembersArrayExpected,
		CodeMembersListEmpty,
		CodeOwnerRoleImmutable,
		CodeProjectNameRequired,
		CodeProjectNameTooLong,
		CodeProjectNameTooShort,
		CodeSubtaskTitleRequired,
		CodeUpdateFieldsRequired,
		CodeUserNotProjectMember:
		return CodeValidation
	default:
		return code
	}
}

var (
	// ErrNotFound — запрошенная сущность не существует (или soft-deleted). → 404
	ErrNotFound = New(CodeNotFound, "not found")

	// ErrForbidden — пользователь аутентифицирован, но не имеет прав на ресурс. → 403
	ErrForbidden = New(CodeForbidden, "forbidden")

	// ErrUnauthorized — пользователь не аутентифицирован. → 401
	ErrUnauthorized = New(CodeUnauthorized, "unauthorized")

	// ErrConflict — нарушение инварианта/уникальности (дубликат и т.п.). → 409
	ErrConflict = New(CodeConflict, "conflict")

	// ErrValidation — некорректные входные данные запроса. → 400
	ErrValidation = New(CodeValidation, "validation failed")
)

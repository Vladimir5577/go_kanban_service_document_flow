package model

// User представляет данные пользователя, получаемые батчем из go_directory_document_flow.
type User struct {
	ID                 int64   `json:"id"`
	Login              string  `json:"login"`
	Lastname           string  `json:"lastname"`
	Firstname          string  `json:"firstname"`
	Patronymic         *string `json:"patronymic,omitempty"`
	AvatarURL          *string `json:"avatar_url,omitempty"`
	AvatarThumbnailURL *string `json:"avatar_thumbnail_url,omitempty"`
	Deleted            bool    `json:"deleted,omitempty"`
}

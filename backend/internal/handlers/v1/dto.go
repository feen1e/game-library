package v1

type RegisterRequest struct {
	Username string `json:"username" validate:"required,min=3,max=32,username"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=16,max=128"`
}

type LoginRequest struct {
	Identifier string `json:"identifier" validate:"required,min=3,username|email"`
	Password   string `json:"password" validate:"required"`
}

type SetCredentialsRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=16,max=128"`
}

type CreateLogRequest struct {
	GameID          int64   `json:"game_id" validate:"required"`
	Status          string  `json:"status" validate:"required,oneof=backlog playing played completed retired shelved dropped wishlist"`
	Rating          *int16  `json:"rating,omitempty" validate:"omitempty,min=1,max=10"`
	Review          *string `json:"review,omitempty"`
	Playtime        *string `json:"playtime,omitempty"`
	ContainsSpoiler bool    `json:"contains_spoiler"`
}

type ChangeUsernameRequest struct {
	Username string `json:"username" validate:"required,username,min=3,max=32"`
}

type ChangeEmailRequest struct {
	Email           string `json:"email" validate:"required,email"`
	CurrentPassword string `json:"current_password" validate:"required"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=16,max=128"`
}

type UpdateProfileRequest struct {
	Bio string `json:"bio" validate:"max=500"`
}

type DeleteAccountRequest struct {
	Password        string `json:"password"`
	ConfirmUsername string `json:"confirm_username" validate:"required"`
}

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

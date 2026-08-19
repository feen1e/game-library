package validators

import (
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
)

type TestUsernameStruct struct {
	Username string `validate:"username"`
}

func TestValidateUsername(t *testing.T) {
	v := validator.New()
	err := v.RegisterValidation("username", ValidateUsername)
	assert.NoError(t, err, "Failed to register custom validator")

	tests := []struct {
		name     string
		username string
		isValid  bool
	}{
		{"Valid letters", "Alice", true},
		{"Valid with numbers", "Bob123", true},
		{"Valid with underscore", "Celi_ne", true},
		{"Valid with hyphen", "dam-ien", true},
		{"Invalid with space", "eustace pro", false},
		{"Invalid with emoji", "fresh😄", false},
		{"Invalid letters", "żółwik", false},
		{"Invalid, email provided", "graham@gmail.com", false},
		{"Invalid with special characters", "haley!:)", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := TestUsernameStruct{Username: tc.username}
			err := v.Struct(s)

			if tc.isValid {
				assert.NoError(t, err, "Expected username '%s' to be valid", tc.username)
			} else {
				assert.Error(t, err, "Expected username '%s' to be invalid", tc.username)
			}
		})
	}
}

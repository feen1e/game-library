package auth

import (
	"os"
	"testing"

	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitializeProviders(t *testing.T) {
	_ = os.Setenv("SESSION_KEY", "secret_session_key")
	_ = os.Setenv("GOOGLE_CLIENT_ID", "google-id")
	_ = os.Setenv("GOOGLE_CLIENT_SECRET", "google-secret")
	_ = os.Setenv("STEAM_API_KEY", "steam-key")

	defer func() {
		_ = os.Unsetenv("SESSION_KEY")
		_ = os.Unsetenv("GOOGLE_CLIENT_ID")
		_ = os.Unsetenv("GOOGLE_CLIENT_SECRET")
		_ = os.Unsetenv("STEAM_API_KEY")
		goth.ClearProviders()
	}()

	InitializeProviders()
	assert.NotNil(t, gothic.Store)

	googleProvider, err := goth.GetProvider("google")
	require.NoError(t, err)
	assert.Equal(t, "google", googleProvider.Name())

	steamProvider, err := goth.GetProvider("steam")
	require.NoError(t, err)
	assert.Equal(t, "steam", steamProvider.Name())
}

func TestCallbackURL(t *testing.T) {
	t.Run("defaults to the local API address", func(t *testing.T) {
		t.Setenv("PUBLIC_URL", "")
		assert.Equal(t, "http://localhost:1323/api/v1/auth/google/callback", callbackURL("google"))
	})

	t.Run("uses the public address of the application", func(t *testing.T) {
		t.Setenv("PUBLIC_URL", "https://games.example.com/")
		assert.Equal(t, "https://games.example.com/api/v1/auth/steam/callback", callbackURL("steam"))
	})
}

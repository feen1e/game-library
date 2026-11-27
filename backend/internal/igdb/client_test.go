package igdb

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockTransport struct {
	roundTripFunc func(req *http.Request) (*http.Response, error)
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return m.roundTripFunc(req)
}

func setupTestEnv(t *testing.T) (*Client, *mockTransport) {
	mr := miniredis.RunT(t)

	redisClient := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	client := NewClient(
		redisClient,
		"fake-client-id",
		"fake-client-secret",
	)

	mockTransport := &mockTransport{}
	client.httpClient.Transport = mockTransport

	t.Cleanup(func() {
		_ = redisClient.Close()
	})

	return client, mockTransport
}

func TestGetAccessToken(t *testing.T) {
	client, mockTransport := setupTestEnv(t)
	ctx := context.Background()

	t.Run("Fetches and caches token", func(t *testing.T) {
		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			assert.Equal(t, http.MethodPost, req.Method)
			assert.Contains(t, req.URL.String(), "id.twitch.tv/oauth2/token")

			assert.Contains(t, req.URL.String(), "client_id=fake-client-id")
			assert.Contains(t, req.URL.String(), "client_secret=fake-client-secret")
			assert.Contains(t, req.URL.String(), "grant_type=client_credentials")

			return &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`{
					"access_token": "test_token",
					"expires_in": 3600
				}`)),
				Header: make(http.Header),
			}, nil
		}

		token, err := client.getAccessToken(ctx)

		assert.NoError(t, err)
		assert.Equal(t, "test_token", token)

		cached, err := client.redisClient.Get(ctx, "igdb:access_token").Result()

		assert.NoError(t, err)
		assert.Equal(t, "test_token", cached)

		// a token valid for less than a day is cached for half of its lifetime
		ttl := client.redisClient.TTL(ctx, "igdb:access_token").Val()
		assert.InDelta(t, (30 * time.Minute).Seconds(), ttl.Seconds(), 5)
	})

	t.Run("Caches a long-lived token until one day before it expires", func(t *testing.T) {
		require.NoError(t, client.redisClient.Del(ctx, "igdb:access_token").Err())
		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"access_token": "long_token", "expires_in": 5184000}`)),
				Header:     make(http.Header),
			}, nil
		}

		_, err := client.getAccessToken(ctx)
		require.NoError(t, err)

		ttl := client.redisClient.TTL(ctx, "igdb:access_token").Val()
		assert.InDelta(t, (60*24*time.Hour - 24*time.Hour).Seconds(), ttl.Seconds(), 5)
	})

	t.Run("Fetches access token from cache", func(t *testing.T) {
		err := client.redisClient.Set(ctx, "igdb:access_token", "cached_token", time.Hour).Err()
		require.NoError(t, err)

		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			t.Fatal("HTTP request should not happen when token is cached")
			return nil, nil
		}

		token, err := client.getAccessToken(ctx)
		assert.NoError(t, err)
		assert.Equal(t, "cached_token", token)
	})
}

func TestPost(t *testing.T) {
	client, mockTransport := setupTestEnv(t)

	err := client.redisClient.Set(context.Background(), "igdb:access_token", "test-token", time.Hour).Err()
	require.NoError(t, err)

	t.Run("Successfully posts query and returns body", func(t *testing.T) {
		query := "fields name; limit 10;"

		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			assert.Equal(t, http.MethodPost, req.Method)
			assert.Equal(t, "Bearer test-token", req.Header.Get("Authorization"))
			assert.Equal(t, "fake-client-id", req.Header.Get("Client-ID"))
			assert.Equal(t, echo.MIMEApplicationJSON, req.Header.Get("Accept"))

			body, err := io.ReadAll(req.Body)
			assert.NoError(t, err)

			assert.Equal(t, query, string(body))

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`[{"id":123, "name":"Test Game"}]`)),
				Header:     make(http.Header),
			}, nil
		}

		body, err := client.Post(context.Background(), "games", query)
		assert.NoError(t, err)
		assert.JSONEq(t, `[{"id":123, "name":"Test Game"}]`, string(body))
	})

	t.Run("Handles IGDB error status codes", func(t *testing.T) {
		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(strings.NewReader(`{"message":"bad query"}`)),
				Header:     make(http.Header),
			}, nil
		}

		result, err := client.Post(context.Background(), "games", "invalid query")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "igdb error 400")
		assert.Contains(t, err.Error(), "bad query")
		assert.Nil(t, result)

		assert.Equal(t, int64(1), client.redisClient.Exists(context.Background(), "igdb:access_token").Val())
	})

	t.Run("Drops a rejected token so the next request fetches a new one", func(t *testing.T) {
		mockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(strings.NewReader(`{"message":"invalid token"}`)),
				Header:     make(http.Header),
			}, nil
		}

		_, err := client.Post(context.Background(), "games", "fields name;")
		require.Error(t, err)
		assert.Equal(t, int64(0), client.redisClient.Exists(context.Background(), "igdb:access_token").Val())
	})
}

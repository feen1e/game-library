package igdb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
)

type Client struct {
	redisClient      *redis.Client
	igdbClientID     string
	igdbClientSecret string
	httpClient       *http.Client
	limiter          *rate.Limiter
}

func NewClient(redisClient *redis.Client, igdbClientID string, igdbClientSecret string) *Client {
	return &Client{
		redisClient:      redisClient,
		igdbClientID:     igdbClientID,
		igdbClientSecret: igdbClientSecret,
		httpClient:       &http.Client{Timeout: 10 * time.Second},
		limiter:          rate.NewLimiter(rate.Limit(4), 4),
	}
}

func (c *Client) SetHttpClientTransport(t http.RoundTripper) {
	c.httpClient.Transport = t
}

func (c *Client) getAccessToken(ctx context.Context) (string, error) {
	redisKey := "igdb:access_token"
	token, err := c.redisClient.Get(ctx, redisKey).Result()
	if err == nil && token != "" {
		return token, nil
	}

	authUrl := fmt.Sprintf("https://id.twitch.tv/oauth2/token?client_id=%s&client_secret=%s&grant_type=client_credentials", c.igdbClientID, c.igdbClientSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, authUrl, nil)
	if err != nil {
		return "", err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("twitch auth failed with status %d", resp.StatusCode)
	}

	var authData struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&authData); err != nil {
		return "", err
	}

	ttl := time.Duration(authData.ExpiresIn)*time.Second - (24 * time.Hour)

	err = c.redisClient.Set(ctx, redisKey, authData.AccessToken, ttl).Err()
	if err != nil {
		return "", fmt.Errorf("failed to cache igdb token: %w", err)
	}

	return authData.AccessToken, nil
}

func (c *Client) Post(ctx context.Context, endpoint string, apicalypseQuery string) ([]byte, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limiter timeout or cancelled: %w", err)
	}

	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get access token: %w", err)
	}

	url := fmt.Sprintf("https://api.igdb.com/v4/%s", endpoint)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBufferString(apicalypseQuery))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Client-ID", c.igdbClientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("igdb error %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

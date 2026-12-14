package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGuardWebhook(t *testing.T) {
	const secret = "s3cret_token"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("handled"))
	})
	handler := guardWebhook(secret, next)

	t.Run("accepts a post with the secret header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(`{"update_id":1}`))
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		rec := httptest.NewRecorder()

		handler(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "handled", rec.Body.String())
	})

	t.Run("rejects a post without the header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(`{"update_id":1}`))
		rec := httptest.NewRecorder()

		handler(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Body.String(), "forbidden")
	})

	t.Run("rejects a wrong secret", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(`{"update_id":1}`))
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "wrong")
		rec := httptest.NewRecorder()

		handler(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("rejects other methods", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/telegram/webhook", nil)
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		rec := httptest.NewRecorder()

		handler(rec, req)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		assert.Equal(t, http.MethodPost, rec.Header().Get("Allow"))
	})

	t.Run("limits the body size", func(t *testing.T) {
		big := strings.Repeat("a", 2<<20)
		req := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(big))
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
		rec := httptest.NewRecorder()

		// The wrapped handler does not read the body, so a too large body is
		// only rejected once something reads it.
		var readErr error
		wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			buf := make([]byte, 1)
			for {
				_, readErr = r.Body.Read(buf)
				if readErr != nil {
					break
				}
			}
		})
		guardWebhook(secret, wrapped)(rec, req)

		assert.Error(t, readErr)
		assert.Contains(t, readErr.Error(), "request body too large")
	})
}

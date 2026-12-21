package telegram

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadURLLimitsSizeAndRedactsToken(t *testing.T) {
	client := &Client{token: "123:secret", httpClient: &http.Client{Timeout: downloadTimeout}}

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("poster"))
	}))
	defer ok.Close()
	data, err := client.downloadURL(context.Background(), ok.URL)
	require.NoError(t, err)
	assert.Equal(t, []byte("poster"), data)

	tooLarge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.CopyN(w, zeroReader{}, maxDownloadSize+1)
	}))
	defer tooLarge.Close()
	_, err = client.downloadURL(context.Background(), tooLarge.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds limit")

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	fastClient := &Client{token: "123:secret", httpClient: &http.Client{Timeout: 10 * time.Millisecond}}
	_, err = fastClient.downloadURL(context.Background(), slow.URL)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "123:secret")
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

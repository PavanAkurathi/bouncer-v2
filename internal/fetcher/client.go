package fetcher

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"bouncer/internal/safety"
)

const maxBodyBytes = 5 << 20 // 5 MiB limit guard

var ErrBodyTooLarge = errors.New("response body exceeds size limit")

var sharedClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           safety.NewSafeDialer(),
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	},
	Timeout: 15 * time.Second,
}

type FetchResult struct {
	Body        []byte
	StatusCode  int
	ContentType string
	Headers     http.Header
	FinalURL    string
}

func FetchRaw(ctx context.Context, targetURL string, customHeaders map[string]string) (*FetchResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; BouncerEngine/2.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	for k, v := range customHeaders {
		req.Header.Set(k, v)
	}

	resp, err := sharedClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, ErrBodyTooLarge
	}

	return &FetchResult{
		Body:        body,
		StatusCode:  resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Headers:     resp.Header.Clone(),
		FinalURL:    resp.Request.URL.String(),
	}, nil
}

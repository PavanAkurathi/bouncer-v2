package main

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"bouncer/internal/fetcher"
	"bouncer/internal/safety"
)

const maxRequestBytes = 8 << 10 // 8 KiB

type BounceRequest struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

type BounceResponse struct {
	Status      int               `json:"status"`
	ContentType string            `json:"content_type"`
	Body        string            `json:"body"`
	Headers     map[string]string `json:"headers"`
	FinalURL    string            `json:"final_url"`
	LatencyMS   int64             `json:"latency_ms"`
}

func handleBounce(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req BounceRequest

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if _, err := safety.ValidateURL(req.URL); err != nil {
		http.Error(w, "target url blocked by security engine", http.StatusForbidden)
		return
	}

	res, err := fetcher.FetchRaw(r.Context(), req.URL, req.Headers)
	if err != nil {
		log.Printf("fetch failed for %s: %v", req.URL, err)
		http.Error(w, "upstream fetch failed", http.StatusBadGateway)
		return
	}

	headers := make(map[string]string, len(res.Headers))
	for k := range res.Headers {
		headers[k] = res.Headers.Get(k)
	}

	writeJSON(w, http.StatusOK, BounceResponse{
		Status:      res.StatusCode,
		ContentType: res.ContentType,
		Body:        string(res.Body),
		Headers:     headers,
		FinalURL:    res.FinalURL,
		LatencyMS:   time.Since(start).Milliseconds(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func auth(token string) func(http.Handler) http.Handler {
	want := []byte(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := []byte(r.Header.Get("X-Bouncer-Token"))
			if subtle.ConstantTimeCompare(got, want) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func main() {
	token := os.Getenv("BOUNCER_TOKEN")
	if token == "" {
		log.Fatal("BOUNCER_TOKEN environment variable required (fail closed)")
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Group(func(r chi.Router) {
		r.Use(auth(token))
		r.Post("/bounce", handleBounce)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("🔥 Bouncer v2 running on :%s", port)
	_ = http.ListenAndServe(":"+port, r)
}

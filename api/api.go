package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"personae-fasti/configs"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"

	"github.com/rs/cors"
)

type APIServer struct {
	Server             *http.Server
	router             *http.ServeMux
	auth               *service.AuthService
	imageUploadTimeout time.Duration
	trustedOrigins     []string
	cookieCredentials  bool
}

type HandlerFunc[Body any] func(httputils.RequestData[Body]) httputils.Responder

type ReadinessCheck func(context.Context) error

func ConfigServer(c *configs.Main, s *service.AuthService, logService *service.LogService, readinessCheck ReadinessCheck) *APIServer {

	router := http.NewServeMux()
	configureHealthEndpoints(router, readinessCheck)

	allowedOrigins := c.App.AllowedOrigins
	if len(allowedOrigins) == 0 {
		if !strings.EqualFold(c.App.Environment, configs.EnvironmentProduction) {
			allowedOrigins = []string{"https://localhost:5173", "http://localhost:5173"}
		} else {
			allowedOrigins = []string{"https://app.storyshard.ru"}
		}
	}
	allowCredentials := c.App.AllowCredentials && !containsWildcard(allowedOrigins)

	crs := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: allowCredentials,
	})

	imageUploadTimeout := durationOrDefault(c.App.ImageUploadTimeout, 120*time.Second)
	readTimeout := durationOrDefault(c.App.ReadTimeout, imageUploadTimeout)
	writeTimeout := durationOrDefault(c.App.WriteTimeout, imageUploadTimeout)
	if readTimeout < imageUploadTimeout {
		readTimeout = imageUploadTimeout
	}
	if writeTimeout < imageUploadTimeout {
		writeTimeout = imageUploadTimeout
	}

	api := &APIServer{
		Server: &http.Server{
			Addr:              c.App.Port,
			Handler:           crs.Handler(logRequests(recoverPanics(router), logService)),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       120 * time.Second,
		},
		router:             router,
		auth:               s,
		imageUploadTimeout: imageUploadTimeout,
		trustedOrigins:     allowedOrigins,
		cookieCredentials:  allowCredentials,
	}

	return api
}

func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				panicDetails := fmt.Errorf("%v\n%s", recovered, debug.Stack())
				setRequestLogError(r.Context(), "panic", panicDetails)
				log.Printf("panic handling %s %s: %v", r.Method, r.URL.Path, panicDetails)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error":     "Внутренняя ошибка сервера",
					"code":      "panic",
					"requestId": requestID(r.Context()),
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func configureHealthEndpoints(router *http.ServeMux, readinessCheck ReadinessCheck) {
	router.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	router.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if readinessCheck != nil {
			if err := readinessCheck(ctx); err != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	})
}

func containsWildcard(origins []string) bool {
	for _, origin := range origins {
		if origin == "*" {
			return true
		}
	}
	return false
}

func durationOrDefault(seconds int, fallback time.Duration) time.Duration {
	if seconds <= 0 {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

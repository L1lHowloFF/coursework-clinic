package http

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"clinic/internal/entity"
	"clinic/internal/usecase"
)

// TokenParser проверяет токен доступа.
type TokenParser interface {
	Parse(token string) (usecase.Actor, error)
}

type ctxKey struct{}

// actorFrom возвращает пользователя из контекста запроса (nil — аноним).
func actorFrom(r *http.Request) *usecase.Actor {
	a, _ := r.Context().Value(ctxKey{}).(*usecase.Actor)
	return a
}

// authenticate читает заголовок Authorization: Bearer <token>. Запрос без токена
// пропускается как анонимный, с неверным токеном — отклоняется.
func authenticate(tokens TokenParser) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" {
				next.ServeHTTP(w, r)
				return
			}
			token, ok := strings.CutPrefix(h, "Bearer ")
			if !ok {
				writeError(w, r, entity.ErrUnauthorized)
				return
			}
			actor, err := tokens.Parse(token)
			if err != nil {
				writeError(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &actor)))
		})
	}
}

// requireAuth пропускает только авторизованных пользователей.
func requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if actorFrom(r) == nil {
			writeError(w, r, entity.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logRequests пишет в журнал метод, путь, код ответа и время обработки.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %v", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

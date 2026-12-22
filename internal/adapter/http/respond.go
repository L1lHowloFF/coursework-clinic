// Package http — REST-контроллеры (часть слоя Интерфейсов): разбирают
// HTTP-запросы, вызывают сценарии и превращают результат в JSON.
package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"clinic/internal/entity"
)

type errorDTO struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("отправка JSON-ответа: %v", err)
	}
}

// writeError переводит ошибку предметной области в HTTP-код.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, entity.ErrValidation):
		status = http.StatusBadRequest
	case errors.Is(err, entity.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, entity.ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, entity.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, entity.ErrConflict):
		status = http.StatusConflict
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		msg = "внутренняя ошибка сервера"
	}
	writeJSON(w, status, errorDTO{Error: msg})
}

// maxJSONBody — предельный размер JSON-запроса.
const maxJSONBody = 1 << 20

// decode читает тело запроса целиком: в нём должен быть ровно один объект JSON,
// а общий размер вместе с данными после объекта — не больше maxJSONBody.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return jsonError(err)
	}
	var extra json.RawMessage
	switch err := dec.Decode(&extra); {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return jsonError(err)
	}
	return fmt.Errorf("%w: после объекта JSON есть лишние данные", entity.ErrValidation)
}

func jsonError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fmt.Errorf("%w: тело запроса больше %d КБ", entity.ErrValidation, tooLarge.Limit>>10)
	}
	return fmt.Errorf("%w: некорректный JSON: %v", entity.ErrValidation, err)
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.Join(entity.ErrValidation, errors.New("некорректный идентификатор"))
	}
	return id, nil
}

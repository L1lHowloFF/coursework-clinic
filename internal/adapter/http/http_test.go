package http

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"clinic/internal/entity"
	"clinic/internal/usecase"
)

func TestDecodeReadsWholeBody(t *testing.T) {
	big := strings.Repeat(" ", maxJSONBody)
	tests := []struct {
		name, body string
		ok         bool
	}{
		{"один объект", `{"name":"a"}`, true},
		{"пробелы после объекта", "{\"name\":\"a\"}\n  ", true},
		{"второй объект", `{"name":"a"}{"name":"b"}`, false},
		{"мусор после объекта", `{"name":"a"} xyz`, false},
		{"общий размер больше предела", `{"name":"a"}` + big, false},
		{"неизвестное поле", `{"other":1}`, false},
		{"пустое тело", ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in struct {
				Name string `json:"name"`
			}
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			err := decode(httptest.NewRecorder(), r, &in)
			if tt.ok && err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if !tt.ok && !errors.Is(err, entity.ErrValidation) {
				t.Fatalf("ожидалась ошибка ввода, получено %v", err)
			}
		})
	}
}

// brokenBody отдаёт часть данных и обрывается, как хранилище при сбое сети.
type brokenBody struct{ io.Reader }

func (brokenBody) Close() error { return nil }

func TestSendFileLogsReadError(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	h := func(w http.ResponseWriter, r *http.Request) {
		body := brokenBody{io.MultiReader(strings.NewReader("часть"), errReader{})}
		sendFile(w, r, usecase.Content{File: entity.MediaFile{ID: 42}, Body: body, ContentType: "image/png"})
	}
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("соединение должно обрываться")
			}
		}()
		h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/media/42", nil))
	}()
	if got := logs.String(); !strings.Contains(got, "файла 42") || !strings.Contains(got, "сбой сети") {
		t.Fatalf("ошибка не попала в журнал: %q", got)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("сбой сети") }

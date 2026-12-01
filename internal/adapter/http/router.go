package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"clinic/api"
	"clinic/web"
)

// NewRouter собирает все маршруты REST API v1.
func NewRouter(h *Handlers, tokens TokenParser) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, logRequests, middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Клиентская часть: веб-страница, контракт OpenAPI и Swagger UI.
	r.Get("/", static("text/html; charset=utf-8", web.Index))
	r.Get("/openapi.yaml", static("application/yaml; charset=utf-8", api.OpenAPI))
	r.Get("/swagger", static("text/html; charset=utf-8", api.SwaggerUI))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(authenticate(tokens))

		// Публичные эндпоинты.
		r.Post("/auth/register", h.register)
		r.Post("/auth/login", h.login)
		r.Get("/specialties", h.listSpecialties)
		r.Get("/doctors", h.listDoctors)
		r.Get("/doctors/{id}", h.getDoctor)
		r.Get("/doctors/{id}/slots", h.listSlots)
		r.Get("/media/{id}", h.downloadMedia(false))
		r.Get("/media/{id}/thumbnail", h.downloadMedia(true))

		// Эндпоинты для авторизованных пользователей.
		r.Group(func(r chi.Router) {
			r.Use(requireAuth)
			r.Get("/auth/me", h.me)

			r.Post("/doctors", h.createDoctor)
			r.Post("/doctors/{id}/slots", h.generateSlots)
			r.Post("/doctors/{id}/photo", h.uploadDoctorPhoto)

			r.Post("/appointments", h.bookAppointment)
			r.Get("/appointments", h.listAppointments)
			r.Get("/appointments/{id}", h.getAppointment)
			r.Post("/appointments/{id}/cancel", h.cancelAppointment)
			r.Post("/appointments/{id}/complete", h.completeAppointment)
			r.Post("/appointments/{id}/documents", h.uploadDocument)
			r.Get("/appointments/{id}/documents", h.listDocuments)

			r.Delete("/media/{id}", h.deleteMedia)
		})
	})
	return r
}

func static(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Write(body)
	}
}

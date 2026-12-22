package http

import (
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"time"

	"clinic/internal/entity"
	"clinic/internal/usecase"
)

// Handlers — контроллер REST API. Каждый метод — один эндпоинт.
type Handlers struct {
	Auth         *usecase.AuthUseCase
	Doctors      *usecase.DoctorUseCase
	Schedule     *usecase.ScheduleUseCase
	Appointments *usecase.AppointmentUseCase
	Media        *usecase.MediaUseCase
	MaxUpload    int64
}

// ---------- Авторизация ----------

func (h *Handlers) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
		Phone    string `json:"phone"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.Auth.Register(r.Context(), usecase.RegisterInput(in))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, authDTO{Token: res.Token, User: toUser(res.User)})
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.Auth.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authDTO{Token: res.Token, User: toUser(res.User)})
}

func (h *Handlers) me(w http.ResponseWriter, r *http.Request) {
	u, err := h.Auth.Me(r.Context(), *actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUser(u))
}

// ---------- Врачи и специальности ----------

func (h *Handlers) listSpecialties(w http.ResponseWriter, r *http.Request) {
	list, err := h.Doctors.Specialties(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapList(list, func(s entity.Specialty) specialtyDTO {
		return specialtyDTO{ID: s.ID, Name: s.Name}
	}))
}

func (h *Handlers) listDoctors(w http.ResponseWriter, r *http.Request) {
	var specialty int64
	if v := r.URL.Query().Get("specialty_id"); v != "" {
		var err error
		if specialty, err = strconv.ParseInt(v, 10, 64); err != nil {
			writeError(w, r, fmt.Errorf("%w: specialty_id", entity.ErrValidation))
			return
		}
	}
	list, err := h.Doctors.List(r.Context(), specialty)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapList(list, toDoctor))
}

func (h *Handlers) getDoctor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	d, err := h.Doctors.Get(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDoctor(d))
}

func (h *Handlers) createDoctor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		FullName    string `json:"full_name"`
		Phone       string `json:"phone"`
		SpecialtyID int64  `json:"specialty_id"`
		Cabinet     string `json:"cabinet"`
		Bio         string `json:"bio"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	d, err := h.Doctors.Create(r.Context(), *actorFrom(r), usecase.CreateDoctorInput(in))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toDoctor(d))
}

// ---------- Расписание ----------

func (h *Handlers) listSlots(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	q := r.URL.Query()
	from, err1 := parseTime(q.Get("from"))
	to, err2 := parseTime(q.Get("to"))
	if err1 != nil || err2 != nil {
		writeError(w, r, fmt.Errorf("%w: from/to в формате RFC 3339", entity.ErrValidation))
		return
	}
	list, err := h.Schedule.List(r.Context(), id, from, to, q.Get("free") == "true")
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapList(list, toSlot))
}

func (h *Handlers) generateSlots(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		From            time.Time `json:"from"`
		To              time.Time `json:"to"`
		DurationMinutes int       `json:"duration_minutes"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	n, err := h.Schedule.Generate(r.Context(), *actorFrom(r), usecase.GenerateInput{
		DoctorID: id, From: in.From, To: in.To, Step: time.Duration(in.DurationMinutes) * time.Minute,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"created": n})
}

// ---------- Записи на приём ----------

func (h *Handlers) bookAppointment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SlotID    int64  `json:"slot_id"`
		Complaint string `json:"complaint"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	a, err := h.Appointments.Book(r.Context(), *actorFrom(r), in.SlotID, in.Complaint)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAppointment(a))
}

func (h *Handlers) listAppointments(w http.ResponseWriter, r *http.Request) {
	list, err := h.Appointments.ListMine(r.Context(), *actorFrom(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapList(list, toAppointment))
}

func (h *Handlers) getAppointment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	a, err := h.Appointments.Get(r.Context(), *actorFrom(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAppointment(a))
}

func (h *Handlers) cancelAppointment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	a, err := h.Appointments.Cancel(r.Context(), *actorFrom(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAppointment(a))
}

func (h *Handlers) completeAppointment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		Notes string `json:"notes"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	a, err := h.Appointments.Complete(r.Context(), *actorFrom(r), id, in.Notes)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAppointment(a))
}

// ---------- Мультимедиа ----------

// readUpload достаёт файл из multipart/form-data (поле "file").
func (h *Handlers) readUpload(w http.ResponseWriter, r *http.Request) (usecase.UploadInput, func(), error) {
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxUpload+1<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return usecase.UploadInput{}, nil, fmt.Errorf("%w: ожидается файл в поле file (multipart/form-data, до %d МБ)", entity.ErrValidation, h.MaxUpload>>20)
	}
	return usecase.UploadInput{Name: hdr.Filename, Content: f}, func() {
		f.Close()
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}, nil
}

func (h *Handlers) uploadDoctorPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	in, done, err := h.readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer done()
	m, err := h.Media.UploadDoctorPhoto(r.Context(), *actorFrom(r), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toMedia(m))
}

func (h *Handlers) uploadDocument(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	in, done, err := h.readUpload(w, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer done()
	m, err := h.Media.UploadDocument(r.Context(), *actorFrom(r), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toMedia(m))
}

func (h *Handlers) listDocuments(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	list, err := h.Media.ListForAppointment(r.Context(), *actorFrom(r), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, mapList(list, toMedia))
}

func (h *Handlers) downloadMedia(thumbnail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			writeError(w, r, err)
			return
		}
		c, err := h.Media.Open(r.Context(), actorFrom(r), id, thumbnail)
		if err != nil {
			writeError(w, r, err)
			return
		}
		sendFile(w, r, c)
	}
}

// sendFile отправляет файл клиенту. Заголовки к моменту ошибки уже ушли, поэтому код
// ответа изменить нельзя: сбой журналируется, а соединение обрывается, чтобы клиент
// не принял неполный файл за целый.
func sendFile(w http.ResponseWriter, r *http.Request, c usecase.Content) {
	defer c.Body.Close()
	w.Header().Set("Content-Type", c.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": c.File.OriginalName}))
	if c.File.Kind == entity.MediaDoctorPhoto {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	} else {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	if n, err := io.Copy(w, c.Body); err != nil {
		log.Printf("%s %s: передача файла %d прервана после %d байт: %v", r.Method, r.URL.Path, c.File.ID, n, err)
		panic(http.ErrAbortHandler)
	}
}

func (h *Handlers) deleteMedia(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.Media.Delete(r.Context(), *actorFrom(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, s)
}

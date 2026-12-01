package http

import (
	"fmt"
	"time"

	"clinic/internal/entity"
)

// Структуры ответов API (контракт описан в api/openapi.yaml).

type userDTO struct {
	ID       int64       `json:"id"`
	Email    string      `json:"email"`
	FullName string      `json:"full_name"`
	Phone    string      `json:"phone"`
	Role     entity.Role `json:"role"`
}

func toUser(u entity.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, FullName: u.FullName, Phone: u.Phone, Role: u.Role}
}

type authDTO struct {
	Token string  `json:"token"`
	User  userDTO `json:"user"`
}

type specialtyDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type doctorDTO struct {
	ID          int64   `json:"id"`
	FullName    string  `json:"full_name"`
	SpecialtyID int64   `json:"specialty_id"`
	Specialty   string  `json:"specialty"`
	Cabinet     string  `json:"cabinet"`
	Bio         string  `json:"bio"`
	PhotoURL    *string `json:"photo_url"`
	ThumbURL    *string `json:"photo_thumbnail_url"`
}

func toDoctor(d entity.Doctor) doctorDTO {
	dto := doctorDTO{ID: d.ID, FullName: d.FullName, SpecialtyID: d.SpecialtyID,
		Specialty: d.Specialty, Cabinet: d.Cabinet, Bio: d.Bio}
	if d.PhotoID != nil {
		photo := fmt.Sprintf("/api/v1/media/%d", *d.PhotoID)
		thumb := photo + "/thumbnail"
		dto.PhotoURL, dto.ThumbURL = &photo, &thumb
	}
	return dto
}

type slotDTO struct {
	ID       int64     `json:"id"`
	DoctorID int64     `json:"doctor_id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Booked   bool      `json:"booked"`
}

func toSlot(s entity.Slot) slotDTO {
	return slotDTO{ID: s.ID, DoctorID: s.DoctorID, StartsAt: s.StartsAt, EndsAt: s.EndsAt, Booked: s.Booked}
}

type appointmentDTO struct {
	ID          int64                    `json:"id"`
	PatientID   int64                    `json:"patient_id"`
	PatientName string                   `json:"patient_name"`
	DoctorID    int64                    `json:"doctor_id"`
	DoctorName  string                   `json:"doctor_name"`
	Specialty   string                   `json:"specialty"`
	Cabinet     string                   `json:"cabinet"`
	SlotID      int64                    `json:"slot_id"`
	StartsAt    time.Time                `json:"starts_at"`
	EndsAt      time.Time                `json:"ends_at"`
	Status      entity.AppointmentStatus `json:"status"`
	Complaint   string                   `json:"complaint"`
	DoctorNotes string                   `json:"doctor_notes"`
	CreatedAt   time.Time                `json:"created_at"`
}

func toAppointment(a entity.Appointment) appointmentDTO {
	return appointmentDTO{ID: a.ID, PatientID: a.PatientID, PatientName: a.PatientName,
		DoctorID: a.DoctorID, DoctorName: a.DoctorName, Specialty: a.Specialty, Cabinet: a.Cabinet,
		SlotID: a.SlotID, StartsAt: a.StartsAt, EndsAt: a.EndsAt, Status: a.Status,
		Complaint: a.Complaint, DoctorNotes: a.DoctorNotes, CreatedAt: a.CreatedAt}
}

type mediaDTO struct {
	ID            int64            `json:"id"`
	Kind          entity.MediaKind `json:"kind"`
	AppointmentID *int64           `json:"appointment_id"`
	OriginalName  string           `json:"original_name"`
	ContentType   string           `json:"content_type"`
	Size          int64            `json:"size"`
	URL           string           `json:"url"`
	ThumbnailURL  *string          `json:"thumbnail_url"`
	CreatedAt     time.Time        `json:"created_at"`
}

func toMedia(m entity.MediaFile) mediaDTO {
	dto := mediaDTO{ID: m.ID, Kind: m.Kind, AppointmentID: m.AppointmentID, OriginalName: m.OriginalName,
		ContentType: m.ContentType, Size: m.Size, URL: fmt.Sprintf("/api/v1/media/%d", m.ID), CreatedAt: m.CreatedAt}
	if m.ThumbnailKey != "" {
		t := dto.URL + "/thumbnail"
		dto.ThumbnailURL = &t
	}
	return dto
}

func mapList[T, D any](list []T, f func(T) D) []D {
	out := make([]D, 0, len(list))
	for _, v := range list {
		out = append(out, f(v))
	}
	return out
}

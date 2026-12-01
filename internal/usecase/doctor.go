package usecase

import (
	"context"
	"fmt"

	"clinic/internal/entity"
)

// DoctorUseCase — каталог врачей и управление их профилями.
type DoctorUseCase struct {
	doctors DoctorRepository
	hasher  PasswordHasher
	now     Clock
}

func NewDoctorUseCase(doctors DoctorRepository, hasher PasswordHasher, now Clock) *DoctorUseCase {
	return &DoctorUseCase{doctors: doctors, hasher: hasher, now: now}
}

// CreateDoctorInput — данные для заведения врача администратором.
type CreateDoctorInput struct {
	Email       string
	Password    string
	FullName    string
	Phone       string
	SpecialtyID int64
	Cabinet     string
	Bio         string
}

// Create заводит врача: учётную запись с ролью doctor и профиль. Только для администратора.
func (uc *DoctorUseCase) Create(ctx context.Context, actor Actor, in CreateDoctorInput) (entity.Doctor, error) {
	if actor.Role != entity.RoleAdmin {
		return entity.Doctor{}, entity.ErrForbidden
	}
	u, err := entity.NewUser(in.Email, in.FullName, in.Phone, entity.RoleDoctor)
	if err != nil {
		return entity.Doctor{}, err
	}
	if err := entity.ValidatePassword(in.Password); err != nil {
		return entity.Doctor{}, err
	}
	d := entity.Doctor{SpecialtyID: in.SpecialtyID, Cabinet: in.Cabinet, Bio: in.Bio}
	if err := d.Validate(); err != nil {
		return entity.Doctor{}, err
	}
	ok, err := uc.doctors.SpecialtyExists(ctx, in.SpecialtyID)
	if err != nil {
		return entity.Doctor{}, err
	}
	if !ok {
		return entity.Doctor{}, fmt.Errorf("%w: специальность не найдена", entity.ErrValidation)
	}
	if u.PasswordHash, err = uc.hasher.Hash(in.Password); err != nil {
		return entity.Doctor{}, err
	}
	u.CreatedAt = uc.now()
	if err := uc.doctors.CreateWithUser(ctx, &u, &d); err != nil {
		return entity.Doctor{}, err
	}
	return uc.doctors.GetByID(ctx, d.ID)
}

// List возвращает врачей, при необходимости — только указанной специальности.
func (uc *DoctorUseCase) List(ctx context.Context, specialtyID int64) ([]entity.Doctor, error) {
	return uc.doctors.List(ctx, specialtyID)
}

// Get возвращает карточку врача.
func (uc *DoctorUseCase) Get(ctx context.Context, id int64) (entity.Doctor, error) {
	return uc.doctors.GetByID(ctx, id)
}

// Specialties возвращает справочник специальностей.
func (uc *DoctorUseCase) Specialties(ctx context.Context) ([]entity.Specialty, error) {
	return uc.doctors.ListSpecialties(ctx)
}

// canManage — может ли actor менять расписание и фото врача doctorID:
// администратор — любого, врач — только себя.
func canManage(ctx context.Context, doctors DoctorRepository, actor Actor, doctorID int64) error {
	switch actor.Role {
	case entity.RoleAdmin:
		_, err := doctors.GetByID(ctx, doctorID)
		return err
	case entity.RoleDoctor:
		d, err := doctors.GetByUserID(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if d.ID != doctorID {
			return entity.ErrForbidden
		}
		return nil
	default:
		return entity.ErrForbidden
	}
}

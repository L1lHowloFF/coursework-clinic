package usecase

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"clinic/internal/entity"
)

// memFiles — файлы, метаданные и очередь удаления в памяти.
type memFiles struct {
	MediaRepository
	objects map[string]bool
	media   map[int64]entity.MediaFile
	queue   []string
	broken  bool // хранилище не удаляет объекты
}

func (f *memFiles) Create(_ context.Context, m *entity.MediaFile) error {
	m.ID = int64(len(f.media) + 1)
	f.media[m.ID] = *m
	return nil
}

func (f *memFiles) remove(id int64) {
	m := f.media[id]
	f.media[id] = entity.MediaFile{}
	f.queue = append(f.queue, m.Keys()...)
}

func (f *memFiles) Enqueue(_ context.Context, keys ...string) error {
	f.queue = append(f.queue, keys...)
	return nil
}

func (f *memFiles) Due(context.Context, int) ([]string, error) { return slices.Clone(f.queue), nil }

func (f *memFiles) Done(_ context.Context, key string) error {
	f.queue = slices.DeleteFunc(f.queue, func(k string) bool { return k == key })
	return nil
}

func (f *memFiles) Failed(context.Context, string, error) error { return nil }

type memStorage struct{ f *memFiles }

func (s memStorage) Put(_ context.Context, key string, _ io.Reader, _ int64, _ string) error {
	s.f.objects[key] = true
	return nil
}

func (s memStorage) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, entity.ErrNotFound
}

func (s memStorage) Delete(_ context.Context, key string) error {
	if s.f.broken {
		return errors.New("хранилище недоступно")
	}
	delete(s.f.objects, key)
	return nil
}

type photoDoctors struct {
	memDoctors
	f     *memFiles
	photo int64
}

func (d *photoDoctors) ReplacePhoto(_ context.Context, _, mediaID int64) error {
	if d.photo != 0 {
		d.f.remove(d.photo)
	}
	d.photo = mediaID
	return nil
}

type fakeImages struct{ err error }

func (i fakeImages) Thumbnail([]byte) ([]byte, error) { return []byte("jpg"), i.err }

const pngHeader = "\x89PNG\r\n\x1a\n"

func setupMedia(images ImageProcessor) (*MediaUseCase, *memFiles) {
	f := &memFiles{objects: map[string]bool{}, media: map[int64]entity.MediaFile{}}
	doctors := &photoDoctors{memDoctors: memDoctors{list: []entity.Doctor{{ID: 1, UserID: doctorU}}}, f: f}
	return NewMediaUseCase(doctors, nil, f, f, memStorage{f}, images, 1<<20, testClock), f
}

// Сбой удаления старого фото не теряется: файлы ждут в очереди и удаляются,
// когда хранилище снова доступно.
func TestOldPhotoRemovedAfterStorageFailure(t *testing.T) {
	ctx := context.Background()
	uc, f := setupMedia(fakeImages{})
	upload := func() entity.MediaFile {
		m, err := uc.UploadDoctorPhoto(ctx, doctor, 1, UploadInput{Name: "a.png", Content: strings.NewReader(pngHeader)})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	old := upload()
	f.broken = true
	fresh := upload()
	if !slices.Equal(f.queue, old.Keys()) {
		t.Fatalf("в очереди %v, ожидались файлы старого фото %v", f.queue, old.Keys())
	}
	if _, err := uc.CleanUp(ctx); err == nil {
		t.Fatal("сбой хранилища должен возвращаться")
	}
	f.broken = false
	if n, err := uc.CleanUp(ctx); err != nil || n != 2 {
		t.Fatalf("удалено %d, ошибка %v; ожидалось 2 объекта", n, err)
	}
	if len(f.queue) != 0 || len(f.objects) != 2 || !f.objects[fresh.ObjectKey] || !f.objects[fresh.ThumbnailKey] {
		t.Fatalf("должны остаться только файлы нового фото: %v, очередь %v", f.objects, f.queue)
	}
}

// Файл, для которого не удалось создать превью, не остаётся в хранилище.
func TestFailedUploadLeavesNoObjects(t *testing.T) {
	uc, f := setupMedia(fakeImages{err: errors.New("битый файл")})
	_, err := uc.UploadDoctorPhoto(context.Background(), doctor, 1, UploadInput{Name: "a.png", Content: strings.NewReader(pngHeader)})
	if !errors.Is(err, entity.ErrValidation) {
		t.Fatalf("ожидалась ошибка ввода, получено %v", err)
	}
	if len(f.objects) != 0 || len(f.queue) != 0 {
		t.Fatalf("остались объекты %v, очередь %v", f.objects, f.queue)
	}
}

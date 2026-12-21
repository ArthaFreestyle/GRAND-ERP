package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/repository"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// tugasTTL is how long a task's state stays readable after its last write. A task is a
// progress report, not a record: what it did lives in the system it acted on.
const tugasTTL = 24 * time.Hour

// catatanTugas is what Redis holds: the response plus its owner, who is not part of it.
type catatanTugas struct {
	IDUser int64               `json:"id_user"`
	Tugas  model.TugasResponse `json:"tugas"`
}

// TugasUseCase answers GET /tugas/{id}. Writing tasks belongs to whichever usecase runs
// them, through simpanTugas.
type TugasUseCase struct {
	Log             *logrus.Logger
	TugasRepository *repository.TugasRepository
}

func NewTugasUseCase(log *logrus.Logger, tugasRepository *repository.TugasRepository) *TugasUseCase {
	return &TugasUseCase{Log: log, TugasRepository: tugasRepository}
}

// Get answers 404 for a task owned by someone else, the same answer an unknown id gets:
// a task's result can name a customer's goods, and a 403 would confirm the id is real.
func (u *TugasUseCase) Get(ctx context.Context, request *model.GetTugasRequest) (*model.TugasResponse, error) {
	if _, err := uuid.Parse(request.ID); err != nil {
		return nil, model.NotFound("tugas tidak ditemukan")
	}

	isi, err := u.TugasRepository.Ambil(ctx, request.ID)
	if err != nil {
		if errors.Is(err, repository.ErrTugasTidakAda) {
			return nil, model.NotFound("tugas tidak ditemukan")
		}

		return nil, err
	}

	var catatan catatanTugas
	if err := json.Unmarshal(isi, &catatan); err != nil {
		return nil, fmt.Errorf("baca tugas %s: %w", request.ID, err)
	}

	if catatan.IDUser != request.ActorID {
		return nil, model.NotFound("tugas tidak ditemukan")
	}

	return &catatan.Tugas, nil
}

// simpanTugas writes the task whole, with hasil marshalled from any value, and moves
// diperbarui_at. Every write restarts the TTL.
func simpanTugas(ctx context.Context, repo *repository.TugasRepository, idUser int64, tugas *model.TugasResponse, hasil any) error {
	if hasil != nil {
		b, err := json.Marshal(hasil)
		if err != nil {
			return fmt.Errorf("hasil tugas: %w", err)
		}
		tugas.Hasil = b
	}
	tugas.DiperbaruiAt = time.Now()

	isi, err := json.Marshal(catatanTugas{IDUser: idUser, Tugas: *tugas})
	if err != nil {
		return fmt.Errorf("tugas: %w", err)
	}

	return repo.Simpan(ctx, tugas.ID, isi, tugasTTL)
}

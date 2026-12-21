package model

import (
	"encoding/json"
	"time"
)

// Task statuses. A task is ANTRE until its goroutine starts, then BERJALAN, then ends
// SELESAI (it ran to the end; hasil says how each item went) or GAGAL (it stopped early;
// error says why, and hasil still says what got done).
const (
	TugasAntre    = "ANTRE"
	TugasBerjalan = "BERJALAN"
	TugasSelesai  = "SELESAI"
	TugasGagal    = "GAGAL"
)

// TugasResponse is one background task as GET /tugas/{id} reports it. hasil's shape
// depends on jenis.
type TugasResponse struct {
	ID       string          `json:"id"`
	Jenis    string          `json:"jenis"`
	Status   string          `json:"status"`
	Progress int             `json:"progress"`
	Pesan    string          `json:"pesan"`
	Hasil    json.RawMessage `json:"hasil"`
	Error    *string         `json:"error"`
	// DiperbaruiAt moves with every step. A BERJALAN task whose DiperbaruiAt stops
	// moving lost its process (a restart); it is never resumed.
	DibuatAt     time.Time `json:"dibuat_at"`
	DiperbaruiAt time.Time `json:"diperbarui_at"`
}

type GetTugasRequest struct {
	ID      string
	ActorID int64
}

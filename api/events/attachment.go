package events

import "github.com/google/uuid"

// AttachmentInfected dikirim saat pemindaian menemukan malware (FR-33, ATT-05). Belum ada tabel
// notifikasi di P-02: audit log menjadi bukti, dan listener notifikasi Admin ditambahkan di P-03.
type AttachmentInfected struct {
	AttachmentID uuid.UUID
	TicketID     uuid.UUID
	UploaderID   uuid.UUID
	Signature    string
}

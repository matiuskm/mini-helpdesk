package tickets

import "slices"

// Status valid (alias `in_progress` dari PRD digabung ke `open`, keputusan PM).
var Statuses = []string{"new", "open", "pending", "resolved", "closed", "cancelled"}

// transitions: transisi yang diizinkan lewat POST /status (diagram PRD §4). Pembatalan memakai /cancel,
// buka kembali memakai Reopen (jendela 7 hari), merge menutup tiket lewat Merge.
var transitions = map[string][]string{
	"new":      {"open"},
	"open":     {"pending", "resolved"},
	"pending":  {"open", "resolved"},
	"resolved": {"closed", "open"},
}

func NormalizeStatus(s string) string {
	if s == "in_progress" {
		return "open"
	}
	return s
}

func ValidStatus(s string) bool { return slices.Contains(Statuses, s) }

func CanTransition(from, to string) bool { return slices.Contains(transitions[from], to) }

func IsActive(status string) bool {
	return status == "new" || status == "open" || status == "pending"
}

func ValidPendingReason(r string) bool { return r == "requester" || r == "third_party" }

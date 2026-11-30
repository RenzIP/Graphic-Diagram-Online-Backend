package handler

import (
	"strings"

	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
)

// guardRoleChange menolak demosi diri sendiri dan demosi admin terakhir.
// adminCount harus dihitung pada transaksi yang sama dengan penulisan.
func guardRoleChange(actorID, targetID uuid.UUID, currentRole, nextRole string, adminCount int64) *pkg.AppError {
	next := strings.ToLower(strings.TrimSpace(nextRole))
	current := strings.ToLower(strings.TrimSpace(currentRole))
	if targetID == actorID && next != "admin" {
		return errSelfRoleChange
	}
	if current == "admin" && next != "admin" && adminCount <= 1 {
		return errLastAdminDemote
	}
	return nil
}

// guardUserDeletion menolak penghapusan akun sendiri dan penghapusan admin
// terakhir.
func guardUserDeletion(actorID, targetID uuid.UUID, currentRole string, adminCount int64) *pkg.AppError {
	if targetID == actorID {
		return errSelfDelete
	}
	if strings.EqualFold(strings.TrimSpace(currentRole), "admin") && adminCount <= 1 {
		return errLastAdminDelete
	}
	return nil
}

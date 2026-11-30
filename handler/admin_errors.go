package handler

import "github.com/RenzIP/Graphic-Diagram-Online/pkg"

// Galat pengaman admin. Seluruh pesan memakai bahasa Indonesia dan tidak
// mengungkap data akun lain.
var (
	errSelfRoleChange = &pkg.AppError{
		Code:       "UNPROCESSABLE",
		Message:    "Tidak dapat mengubah peran akun sendiri.",
		HTTPStatus: 422,
	}
	errSelfDelete = &pkg.AppError{
		Code:       "UNPROCESSABLE",
		Message:    "Tidak dapat menghapus akun sendiri.",
		HTTPStatus: 422,
	}
	errLastAdminDemote = &pkg.AppError{
		Code:       "CONFLICT",
		Message:    "Tidak dapat menurunkan admin terakhir.",
		HTTPStatus: 409,
	}
	errLastAdminDelete = &pkg.AppError{
		Code:       "CONFLICT",
		Message:    "Tidak dapat menghapus admin terakhir.",
		HTTPStatus: 409,
	}
	errWorkspaceOwnerHasMembers = &pkg.AppError{
		Code:       "CONFLICT",
		Message:    "Ruang kerja masih memiliki anggota lain. Pindahkan kepemilikan terlebih dahulu.",
		HTTPStatus: 409,
	}
	errAdminTargetNotFound = &pkg.AppError{
		Code:       "NOT_FOUND",
		Message:    "Akun tidak ditemukan.",
		HTTPStatus: 404,
	}
	errAdminAccessChanged = &pkg.AppError{
		Code:       "FORBIDDEN",
		Message:    "Akses admin sudah tidak berlaku.",
		HTTPStatus: 403,
	}
	errWorkspaceNotFound = &pkg.AppError{
		Code:       "NOT_FOUND",
		Message:    "Ruang kerja tidak ditemukan.",
		HTTPStatus: 404,
	}
	errDocumentNotFound = &pkg.AppError{
		Code:       "NOT_FOUND",
		Message:    "Diagram tidak ditemukan.",
		HTTPStatus: 404,
	}
)

func guardDetail(base *pkg.AppError, key string, value any) *pkg.AppError {
	return base.WithDetails(map[string]any{key: value})
}

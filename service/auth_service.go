package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/RenzIP/Graphic-Diagram-Online/dto"
	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/repository"
)

type AuthService struct {
	userRepo *repository.UserRepo
	sessions *repository.RefreshTokenRepo
}

func NewAuthService(userRepo *repository.UserRepo, sessionRepo *repository.RefreshTokenRepo) *AuthService {
	return &AuthService{userRepo: userRepo, sessions: sessionRepo}
}

// SessionState returns the user's current token_version and whether the account
// is active. Used by auth middleware to reject revoked tokens.
func (s *AuthService) SessionState(ctx context.Context, userID uuid.UUID) (int, bool, *pkg.AppError) {
	version, status, appErr := s.userRepo.SessionState(ctx, userID)
	if appErr != nil {
		return 0, false, appErr
	}
	return version, strings.EqualFold(status, "active"), nil
}

// CreateRefreshSession creates a new opaque refresh token for the user and
// stores only its hash in the database.
func (s *AuthService) CreateRefreshSession(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, *pkg.AppError) {
	if s.sessions == nil {
		return "", pkg.ErrInternal.WithMessage("session store unavailable")
	}
	raw, hash, err := repository.GenerateRefreshToken()
	if err != nil {
		return "", pkg.ErrInternal.WithMessage("failed to generate refresh token").WithCause(err)
	}
	if appErr := s.sessions.Create(ctx, userID, hash, time.Now().Add(ttl)); appErr != nil {
		return "", appErr
	}
	return raw, nil
}

// RotateRefreshSession validates a refresh token, rotates it (revoking the old
// one and issuing a new one), and returns the user plus the new raw token.
// Reuse of an already-rotated token revokes every session for that user.
func (s *AuthService) RotateRefreshSession(ctx context.Context, raw string, ttl time.Duration) (*model.UserProfile, string, *pkg.AppError) {
	if strings.TrimSpace(raw) == "" {
		return nil, "", pkg.ErrUnauthorized.WithMessage("refresh token is required")
	}
	if s.sessions == nil {
		return nil, "", pkg.ErrInternal.WithMessage("session store unavailable")
	}
	hash := repository.HashRefreshToken(raw)
	row, appErr := s.sessions.FindByHash(ctx, hash)
	if appErr != nil {
		return nil, "", appErr
	}
	if row == nil {
		return nil, "", pkg.ErrUnauthorized.WithMessage("invalid refresh token")
	}
	now := time.Now()
	if row.RevokedAt != nil {
		_ = s.RevokeAllSessions(ctx, row.UserID)
		return nil, "", pkg.ErrUnauthorized.WithMessage("refresh token already used")
	}
	if !now.Before(row.ExpiresAt) {
		_ = s.sessions.RevokeToken(ctx, hash, now)
		return nil, "", pkg.ErrUnauthorized.WithMessage("refresh token expired")
	}

	user, appErr := s.userRepo.FindByID(ctx, row.UserID)
	if appErr != nil {
		return nil, "", appErr
	}
	if user == nil || !strings.EqualFold(user.Status, "active") {
		return nil, "", pkg.ErrUnauthorized.WithMessage("akun tidak aktif")
	}

	rawNew, hashNew, err := repository.GenerateRefreshToken()
	if err != nil {
		return nil, "", pkg.ErrInternal.WithMessage("failed to generate refresh token").WithCause(err)
	}
	next := &model.RefreshToken{
		ID:        uuid.New(),
		UserID:    row.UserID,
		TokenHash: hashNew,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	if appErr := s.sessions.RotateAtomically(ctx, row.ID, next, now); appErr != nil {
		if appErr.HTTPStatus == 401 {
			_ = s.RevokeAllSessions(ctx, row.UserID)
		}
		return nil, "", appErr
	}
	return user, rawNew, nil
}

// UserIDByRefreshToken resolves the owner of a refresh token without rotating it.
func (s *AuthService) UserIDByRefreshToken(ctx context.Context, raw string) (uuid.UUID, *pkg.AppError) {
	if s.sessions == nil || strings.TrimSpace(raw) == "" {
		return uuid.Nil, nil
	}
	row, appErr := s.sessions.FindByHash(ctx, repository.HashRefreshToken(raw))
	if appErr != nil {
		return uuid.Nil, appErr
	}
	if row == nil {
		return uuid.Nil, nil
	}
	return row.UserID, nil
}

// RevokeAllSessions revokes every refresh token and access token for a user.
func (s *AuthService) RevokeAllSessions(ctx context.Context, userID uuid.UUID) *pkg.AppError {
	if userID == uuid.Nil {
		return nil
	}
	if s.sessions != nil {
		if appErr := s.sessions.RevokeAllForUser(ctx, userID, time.Now()); appErr != nil {
			return appErr
		}
	}
	return s.userRepo.IncrementTokenVersion(ctx, userID)
}

func (s *AuthService) GetProfile(ctx context.Context, userID uuid.UUID) (*dto.AuthMeResp, *pkg.AppError) {
	user, appErr := s.userRepo.FindByID(ctx, userID)
	if appErr != nil {
		return nil, appErr
	}
	if user == nil {
		return nil, pkg.ErrNotFound.WithMessage("akun tidak ditemukan")
	}

	return userResponse(user), nil
}

func (s *AuthService) UpdateProfile(ctx context.Context, userID uuid.UUID, req dto.UpdateProfileReq) (*dto.AuthMeResp, *pkg.AppError) {
	if appErr := pkg.Validate(req); appErr != nil {
		return nil, appErr
	}

	user, appErr := s.userRepo.FindByID(ctx, userID)
	if appErr != nil {
		return nil, appErr
	}
	if user == nil {
		return nil, pkg.ErrNotFound.WithMessage("akun tidak ditemukan")
	}

	if req.Username != nil {
		newUsername := strings.ToLower(strings.TrimSpace(*req.Username))
		if user.Username == nil || newUsername != *user.Username {
			// check for conflict
			existing, appErr := s.userRepo.FindByUsername(ctx, newUsername)
			if appErr != nil {
				return nil, appErr
			}
			if existing != nil {
				return nil, pkg.ErrConflict.WithMessage("Pendaftaran gagal. Periksa kembali data yang Anda masukkan.")
			}
			user.Username = &newUsername
		}
	}
	if req.Name != nil {
		user.Name = req.Name
	}
	if req.FullName != nil {
		user.FullName = req.FullName
	}

	if _, appErr := s.userRepo.Upsert(ctx, user); appErr != nil {
		return nil, appErr
	}

	return userResponse(user), nil
}

func (s *AuthService) Register(ctx context.Context, req dto.RegisterReq) (*model.UserProfile, *pkg.AppError) {
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))

	if appErr := pkg.Validate(req); appErr != nil {
		return nil, appErr
	}

	existingUser, appErr := s.userRepo.FindByUsernameOrEmail(ctx, req.Username)
	if appErr != nil {
		return nil, appErr
	}
	if existingUser != nil {
		return nil, pkg.ErrConflict.WithMessage("Pendaftaran gagal. Periksa kembali data yang Anda masukkan.")
	}

	existingEmail, appErr := s.userRepo.FindByEmail(ctx, req.Email)
	if appErr != nil {
		return nil, appErr
	}
	if existingEmail != nil {
		return nil, pkg.ErrConflict.WithMessage("Pendaftaran gagal. Periksa kembali data yang Anda masukkan.")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("Gagal mengamankan kata sandi.")
	}

	hash := string(passwordHash)
	user := &model.UserProfile{
		ID:        uuid.New(),
		Name:      &req.Name,
		Username:  &req.Username,
		Email:     &req.Email,
		Password:  &hash,
		Provider:  "local",
		Role:      "user", // Always force to "user" - never accept from client
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if appErr := s.userRepo.Create(ctx, user); appErr != nil {
		return nil, appErr
	}

	return user, nil
}

func (s *AuthService) Login(ctx context.Context, req dto.LoginReq) (*model.UserProfile, *pkg.AppError) {
	req.Identifier = strings.ToLower(strings.TrimSpace(req.Identifier))
	if appErr := pkg.Validate(req); appErr != nil {
		return nil, appErr
	}

	user, appErr := s.userRepo.FindByUsernameOrEmail(ctx, req.Identifier)
	if appErr != nil {
		return nil, appErr
	}
	if user == nil {
		// Pesan yang sama dengan kata sandi salah agar endpoint login tidak
		// membocorkan keberadaan akun pengguna lain.
		return nil, pkg.ErrUnauthorized.WithMessage("identitas atau kata sandi salah")
	}
	if user.Password == nil || *user.Password == "" {
		return nil, pkg.ErrUnauthorized.WithMessage("identitas atau kata sandi salah")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(req.Password)); err != nil {
		return nil, pkg.ErrUnauthorized.WithMessage("identitas atau kata sandi salah")
	}

	return user, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, req dto.ChangePasswordReq) *pkg.AppError {
	if appErr := pkg.Validate(req); appErr != nil {
		return appErr
	}

	user, appErr := s.userRepo.FindByID(ctx, userID)
	if appErr != nil {
		return appErr
	}
	if user == nil {
		return pkg.ErrNotFound.WithMessage("akun tidak ditemukan")
	}
	if user.Password == nil || *user.Password == "" {
		return pkg.ErrBadRequest.WithMessage("Akun ini tidak memakai kata sandi lokal.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(req.CurrentPassword)); err != nil {
		return pkg.ErrUnauthorized.WithMessage("Kata sandi saat ini tidak benar.")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return pkg.ErrInternal.WithMessage("Gagal mengamankan kata sandi.")
	}

	if appErr := s.userRepo.UpdatePassword(ctx, userID, string(passwordHash)); appErr != nil {
		return appErr
	}
	if s.sessions != nil {
		if appErr := s.sessions.RevokeAllForUser(ctx, userID, time.Now()); appErr != nil {
			return appErr
		}
	}
	return nil
}

func (s *AuthService) UserResponse(user *model.UserProfile) dto.AuthUserResp {
	return *userResponse(user)
}

func (s *AuthService) UpsertProfile(ctx context.Context, userID uuid.UUID, email string, fullName, avatarURL *string) (*model.UserProfile, *pkg.AppError) {
	email = strings.ToLower(strings.TrimSpace(email))

	var existing *model.UserProfile
	var err *pkg.AppError

	if email != "" {
		existing, err = s.userRepo.FindByEmail(ctx, email)
		if err != nil {
			return nil, err
		}
	}

	if existing == nil {
		existing, err = s.userRepo.FindByID(ctx, userID)
		if err != nil {
			return nil, err
		}
	}

	var userToUpsert *model.UserProfile
	if existing == nil {
		// New user: use oauth generated username and full name
		username := usernameFromOAuth(email, fullName, userID)
		userToUpsert = &model.UserProfile{
			ID:        userID,
			Name:      fullName,
			Username:  &username,
			Email:     optionalString(email),
			FullName:  fullName,
			Avatar:    avatarURL,
			AvatarURL: avatarURL,
			Provider:  "oauth",
			Role:      "user",
			Status:    "active",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
	} else {
		// Existing user: preserve their edited username and full name
		userToUpsert = existing

		// ALWAYS sync email if it was missing
		if email != "" && (userToUpsert.Email == nil || *userToUpsert.Email == "") {
			userToUpsert.Email = &email
		}
		// ALWAYS sync FullName/Name if it was missing
		if fullName != nil && *fullName != "" {
			if userToUpsert.FullName == nil || *userToUpsert.FullName == "" {
				userToUpsert.FullName = fullName
			}
			if userToUpsert.Name == nil || *userToUpsert.Name == "" {
				userToUpsert.Name = fullName
			}
		}

		if avatarURL != nil && (userToUpsert.AvatarURL == nil || *userToUpsert.AvatarURL == "") {
			userToUpsert.AvatarURL = avatarURL
			userToUpsert.Avatar = avatarURL
		}
		if userToUpsert.Provider == "local" {
			userToUpsert.Provider = "oauth_linked"
		}
	}

	return s.userRepo.Upsert(ctx, userToUpsert)
}

func userResponse(user *model.UserProfile) *dto.AuthMeResp {
	return &dto.AuthMeResp{
		ID:        user.ID.String(),
		Name:      user.Name,
		Username:  user.Username,
		Email:     user.Email,
		Role:      user.Role,
		Provider:  user.Provider,
		Avatar:    user.Avatar,
		Status:    user.Status,
		FullName:  user.FullName,
		AvatarURL: user.AvatarURL,
	}
}

func usernameFromOAuth(email string, fullName *string, userID uuid.UUID) string {
	suffix := strings.ReplaceAll(userID.String(), "-", "")
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}

	if email != "" {
		base := strings.Split(email, "@")[0]
		base = strings.ToLower(strings.TrimSpace(base))
		if base != "" {
			return base + "_" + suffix
		}
	}
	if fullName != nil {
		base := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(*fullName), " ", "_"))
		if base != "" {
			return base + "_" + suffix
		}
	}

	return "user_" + strings.ReplaceAll(userID.String(), "-", "")
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

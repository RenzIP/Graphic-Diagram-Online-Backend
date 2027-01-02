package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/RenzIP/Graphic-Diagram-Online/config"
	"github.com/RenzIP/Graphic-Diagram-Online/dto"
	"github.com/RenzIP/Graphic-Diagram-Online/middleware"
	"github.com/RenzIP/Graphic-Diagram-Online/model"
	"github.com/RenzIP/Graphic-Diagram-Online/pkg"
	"github.com/RenzIP/Graphic-Diagram-Online/service"
)

type AuthHandler struct {
	authSvc *service.AuthService
	cfg     *config.Config
	audit   middleware.AuditWriter
}

func NewAuthHandler(authSvc *service.AuthService, cfg *config.Config, audit ...middleware.AuditWriter) *AuthHandler {
	var writer middleware.AuditWriter
	if len(audit) > 0 {
		writer = audit[0]
	}
	return &AuthHandler{authSvc: authSvc, cfg: cfg, audit: writer}
}

func (h *AuthHandler) auditEvent(c *fiber.Ctx, action string, actorID uuid.UUID, actorRole, actorLabel, objectType, objectID, result string, meta map[string]any) {
	if h.audit == nil {
		return
	}
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		id := actorID
		actor = &id
	}
	metadata := model.JSONB(`{}`)
	if meta != nil {
		if raw, err := json.Marshal(meta); err == nil {
			metadata = model.JSONB(raw)
		}
	}
	reqID, _ := c.Locals("requestId").(string)
	entry := &model.AuditLog{
		ActorID:    actor,
		ActorRole:  actorRole,
		ActorLabel: actorLabel,
		Action:     action,
		ObjectType: objectType,
		ObjectID:   objectID,
		Result:     result,
		IP:         c.IP(),
		RequestID:  reqID,
		Metadata:   metadata,
	}
	if err := h.audit.Log(context.Background(), entry); err != nil {
		log.Printf("[AUDIT] auth event failed action=%s request_id=%s: %v", action, reqID, err)
	}
}

// Register godoc
// @Summary      Register a new user
// @Description  Creates a new user account and returns an auth token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body dto.RegisterReq true "Registration Details"
// @Success      201  {object}  dto.AuthCallbackResp
// @Failure      400  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /register [post]
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var req dto.RegisterReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}

	user, appErr := h.authSvc.Register(c.UserContext(), req)
	if appErr != nil {
		return handleError(c, appErr)
	}

	resp, appErr := h.buildAuthSession(c.UserContext(), user)
	if appErr != nil {
		return handleError(c, appErr)
	}
	h.setRefreshCookie(c, resp.RefreshToken)
	h.auditEvent(c, "auth.register.success", user.ID, user.Role, usernameOf(user), "user", user.ID.String(), "success", map[string]any{"status": 201})

	return pkg.WriteSuccess(c, fiber.StatusCreated, resp)
}

// Login godoc
// @Summary      Login user
// @Description  Authenticates a user and returns an auth token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body dto.LoginReq true "Login Credentials"
// @Success      200  {object}  dto.AuthCallbackResp
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /login [post]
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var req dto.LoginReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}

	user, appErr := h.authSvc.Login(c.UserContext(), req)
	if appErr != nil {
		h.auditEvent(c, "auth.login.failed", uuid.Nil, "", strings.TrimSpace(req.Identifier), "user", "", "failure", map[string]any{
			"status": appErr.HTTPStatus, "code": appErr.Code,
		})
		return handleError(c, appErr)
	}

	resp, appErr := h.buildAuthSession(c.UserContext(), user)
	if appErr != nil {
		return handleError(c, appErr)
	}
	h.setRefreshCookie(c, resp.RefreshToken)
	h.auditEvent(c, "auth.login.success", user.ID, user.Role, usernameOf(user), "user", user.ID.String(), "success", map[string]any{"status": 200})

	return pkg.WriteSuccess(c, fiber.StatusOK, resp)
}

// Refresh rotates a refresh token and issues a new access token.
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	var req dto.RefreshReq
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
		}
	}
	raw := h.refreshTokenFromRequest(c, req.RefreshToken)
	if strings.TrimSpace(raw) == "" {
		return handleError(c, pkg.ErrUnauthorized.WithMessage("refresh token is required"))
	}

	user, newRefresh, appErr := h.authSvc.RotateRefreshSession(c.UserContext(), raw, h.refreshTTL())
	if appErr != nil {
		return handleError(c, appErr)
	}
	token, err := h.signJWT(user.ID, usernameOf(user), user.Role, user.TokenVersion)
	if err != nil {
		return handleError(c, pkg.ErrInternal.WithMessage("failed to sign auth token").WithCause(err))
	}
	h.setRefreshCookie(c, newRefresh)
	h.auditEvent(c, "auth.refresh.success", user.ID, user.Role, usernameOf(user), "user", user.ID.String(), "success", map[string]any{"status": 200})
	return pkg.WriteSuccess(c, fiber.StatusOK, &dto.AuthCallbackResp{
		Token:        token,
		RefreshToken: newRefresh,
		ExpiresIn:    int(h.accessTTL().Seconds()),
		User:         h.authSvc.UserResponse(user),
	})
}

// Logout revokes all active sessions for the account identified by the
// supplied refresh token and/or access token.
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	var req dto.LogoutReq
	if len(c.Body()) > 0 {
		_ = c.BodyParser(&req)
	}
	rawRefresh := h.refreshTokenFromRequest(c, req.RefreshToken)

	userID := uuid.Nil
	if strings.TrimSpace(rawRefresh) != "" {
		if uid, appErr := h.authSvc.UserIDByRefreshToken(c.UserContext(), rawRefresh); appErr == nil && uid != uuid.Nil {
			userID = uid
		}
	}
	if userID == uuid.Nil {
		if uid, ok := h.userIDFromAuthorization(c.Get("Authorization")); ok {
			userID = uid
		}
	}
	if userID != uuid.Nil {
		if appErr := h.authSvc.RevokeAllSessions(c.UserContext(), userID); appErr != nil {
			return handleError(c, appErr)
		}
	}
	h.clearRefreshCookie(c)
	if userID != uuid.Nil {
		h.auditEvent(c, "auth.logout", userID, middleware.GetRole(c), "", "user", userID.String(), "success", map[string]any{"status": 200})
	}
	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{"message": "logged out"})
}

func (h *AuthHandler) cookieSameSite() string {
	if h.cfg != nil && h.cfg.Env == "production" {
		return "None"
	}
	return "Lax"
}

func (h *AuthHandler) setRefreshCookie(c *fiber.Ctx, raw string) {
	if raw == "" {
		return
	}
	secure := h.cfg != nil && h.cfg.Env == "production"
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    raw,
		Path:     "/",
		HTTPOnly: true,
		Secure:   secure,
		SameSite: h.cookieSameSite(),
		MaxAge:   int(h.refreshTTL().Seconds()),
	})
}

func (h *AuthHandler) clearRefreshCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   h.cfg != nil && h.cfg.Env == "production",
		SameSite: h.cookieSameSite(),
		MaxAge:   -1,
		Expires:  time.Now().Add(-time.Hour),
	})
}

func (h *AuthHandler) refreshTokenFromRequest(c *fiber.Ctx, bodyToken string) string {
	// Explicit body token takes precedence over the ambient cookie so API/CLI
	// callers cannot be confused with cookie-based browser sessions.
	if token := strings.TrimSpace(bodyToken); token != "" {
		return token
	}
	return strings.TrimSpace(c.Cookies("refresh_token"))
}

func (h *AuthHandler) userIDFromAuthorization(header string) (uuid.UUID, bool) {
	if header == "" {
		return uuid.Nil, false
	}
	parts := strings.SplitN(header, " ", 2)
	tokenStr := ""
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		tokenStr = parts[1]
	} else if len(parts) == 1 {
		tokenStr = parts[0]
	}
	if tokenStr == "" {
		return uuid.Nil, false
	}
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(h.cfg.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, false
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil, false
	}
	sub, _ := claims["sub"].(string)
	uid, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, false
	}
	return uid, true
}

// ChangePassword godoc
// @Summary      Change Password
// @Description  Allows an authenticated user to change their password
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body dto.ChangePasswordReq true "Password Data"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  pkg.AppError
// @Failure      401  {object}  pkg.AppError
// @Failure      500  {object}  pkg.AppError
// @Router       /change-password [post]
func (h *AuthHandler) ChangePassword(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)

	var req dto.ChangePasswordReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}

	if appErr := h.authSvc.ChangePassword(c.UserContext(), userID, req); appErr != nil {
		return handleError(c, appErr)
	}
	h.auditEvent(c, "auth.password.changed", userID, middleware.GetRole(c), "", "user", userID.String(), "success", map[string]any{"status": 200})

	return pkg.WriteSuccess(c, fiber.StatusOK, fiber.Map{
		"message": "password changed successfully",
	})
}

func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)

	profile, appErr := h.authSvc.GetProfile(c.UserContext(), userID)
	if appErr != nil {
		return handleError(c, appErr)
	}

	return pkg.WriteSuccess(c, fiber.StatusOK, profile)
}

func (h *AuthHandler) UpdateProfile(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)

	var req dto.UpdateProfileReq
	if err := c.BodyParser(&req); err != nil {
		return handleError(c, pkg.ErrBadRequest.WithMessage("invalid request body"))
	}

	profile, appErr := h.authSvc.UpdateProfile(c.UserContext(), userID, req)
	if appErr != nil {
		return handleError(c, appErr)
	}

	return pkg.WriteSuccess(c, fiber.StatusOK, profile)
}

func (h *AuthHandler) GoogleLogin(c *fiber.Ctx) error {
	redirectURI := h.oauthRedirectURI("google")

	// Generate CSRF state parameter
	state := uuid.New().String()
	c.Cookie(&fiber.Cookie{
		Name:     "oauth_state",
		Value:    state,
		HTTPOnly: true,
		Secure:   h.cfg.Env == "production",
		SameSite: "Lax",
		MaxAge:   600, // 10 minutes
	})

	url := fmt.Sprintf(
		"https://accounts.google.com/o/oauth2/v2/auth?client_id=%s&redirect_uri=%s&response_type=code&scope=openid%%20email%%20profile&access_type=offline&prompt=consent&state=%s",
		h.cfg.GoogleClientID,
		redirectURI,
		state,
	)
	return c.Redirect(url, fiber.StatusTemporaryRedirect)
}

func (h *AuthHandler) GoogleCallback(c *fiber.Ctx) error {
	log.Println("[Auth] GoogleCallback handler entered")

	// Verify CSRF state parameter
	state := c.Query("state")
	cookieState := c.Cookies("oauth_state")
	if state == "" || cookieState == "" || state != cookieState {
		// Never log CSRF state values — they are single-use secrets.
		log.Println("[Auth] Google callback CSRF validation failed")
		return c.Redirect(h.cfg.FrontendURL+"/login?error=csrf_validation_failed", fiber.StatusTemporaryRedirect)
	}
	// Clear the state cookie
	c.Cookie(&fiber.Cookie{
		Name:     "oauth_state",
		Value:    "",
		HTTPOnly: true,
		MaxAge:   -1,
	})

	code := c.Query("code")
	if code == "" {
		log.Println("[Auth] Google callback error: missing authorization code")
		return c.Redirect(h.cfg.FrontendURL+"/login?error=missing_code", fiber.StatusTemporaryRedirect)
	}

	redirectURI := h.oauthRedirectURI("google")
	log.Printf("[Auth] Exchanging Google code. redirect_uri=%s", redirectURI)
	tokenResp, err := exchangeGoogleCode(code, h.cfg.GoogleClientID, h.cfg.GoogleClientSecret, redirectURI)
	if err != nil {
		log.Printf("[Auth] Google code exchange failed: %v", err)
		return c.Redirect(h.cfg.FrontendURL+"/login?error=exchange_failed", fiber.StatusTemporaryRedirect)
	}

	log.Println("[Auth] Fetching Google user info")
	userInfo, err := fetchGoogleUserInfo(tokenResp.AccessToken)
	if err != nil {
		log.Printf("[Auth] Google user info failed: %v", err)
		return c.Redirect(h.cfg.FrontendURL+"/login?error=userinfo_failed", fiber.StatusTemporaryRedirect)
	}

	log.Printf("[Auth] Completing Google OAuth for sub=%s, email=%s", userInfo.Sub, userInfo.Email)
	return h.completeOAuth(c, userInfo.Sub, userInfo.Email, userInfo.Name, userInfo.Picture)
}

func (h *AuthHandler) GitHubLogin(c *fiber.Ctx) error {
	redirectURI := h.oauthRedirectURI("github")

	// Generate CSRF state parameter
	state := uuid.New().String()
	c.Cookie(&fiber.Cookie{
		Name:     "oauth_state",
		Value:    state,
		HTTPOnly: true,
		Secure:   h.cfg.Env == "production",
		SameSite: "Lax",
		MaxAge:   600, // 10 minutes
	})

	url := fmt.Sprintf(
		"https://github.com/login/oauth/authorize?client_id=%s&redirect_uri=%s&scope=user:email&state=%s",
		h.cfg.GitHubClientID,
		redirectURI,
		state,
	)
	return c.Redirect(url, fiber.StatusTemporaryRedirect)
}

func (h *AuthHandler) GitHubCallback(c *fiber.Ctx) error {
	// Verify CSRF state parameter
	state := c.Query("state")
	cookieState := c.Cookies("oauth_state")
	if state == "" || cookieState == "" || state != cookieState {
		// Never log CSRF state values — they are single-use secrets.
		log.Println("[Auth] GitHub callback CSRF validation failed")
		return c.Redirect(h.cfg.FrontendURL+"/login?error=csrf_validation_failed", fiber.StatusTemporaryRedirect)
	}
	// Clear the state cookie
	c.Cookie(&fiber.Cookie{
		Name:     "oauth_state",
		Value:    "",
		HTTPOnly: true,
		MaxAge:   -1,
	})

	code := c.Query("code")
	if code == "" {
		return c.Redirect(h.cfg.FrontendURL+"/login?error=missing_code", fiber.StatusTemporaryRedirect)
	}

	redirectURI := h.oauthRedirectURI("github")
	accessToken, err := exchangeGitHubCode(code, h.cfg.GitHubClientID, h.cfg.GitHubClientSecret, redirectURI)
	if err != nil {
		log.Printf("[Auth] GitHub code exchange failed: %v", err)
		return c.Redirect(h.cfg.FrontendURL+"/login?error=exchange_failed", fiber.StatusTemporaryRedirect)
	}

	userInfo, err := fetchGitHubUserInfo(accessToken)
	if err != nil {
		log.Printf("[Auth] GitHub user info failed: %v", err)
		return c.Redirect(h.cfg.FrontendURL+"/login?error=userinfo_failed", fiber.StatusTemporaryRedirect)
	}

	userUUID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("github:"+fmt.Sprint(userInfo.ID)))
	return h.completeOAuth(c, userUUID.String(), userInfo.Email, userInfo.Name, userInfo.AvatarURL)
}

func (h *AuthHandler) completeOAuth(c *fiber.Ctx, providerUserID, email, fullName, avatarURL string) error {
	userID, err := uuid.Parse(providerUserID)
	if err != nil {
		userID = uuid.NewSHA1(uuid.NameSpaceURL, []byte(providerUserID))
	}

	// Upsert user and get the profile with role from DB
	user, appErr := h.authSvc.UpsertProfile(c.UserContext(), userID, email, strPtr(fullName), strPtr(avatarURL))
	if appErr != nil {
		return c.Redirect(h.cfg.FrontendURL+"/login?error=profile_failed", fiber.StatusTemporaryRedirect)
	}

	// Use the database profile (role/username/token_version) for the session.
	session, appErr := h.buildAuthSession(c.UserContext(), user)
	if appErr != nil {
		return c.Redirect(h.cfg.FrontendURL+"/login?error=token_failed", fiber.StatusTemporaryRedirect)
	}

	h.setRefreshCookie(c, session.RefreshToken)
	callbackURL := fmt.Sprintf("%s/auth/callback", h.cfg.FrontendURL)
	return c.Redirect(callbackURL, fiber.StatusTemporaryRedirect)
}

func (h *AuthHandler) buildAuthSession(ctx context.Context, user *model.UserProfile) (*dto.AuthCallbackResp, *pkg.AppError) {
	token, err := h.signJWT(user.ID, usernameOf(user), user.Role, user.TokenVersion)
	if err != nil {
		return nil, pkg.ErrInternal.WithMessage("failed to sign auth token").WithCause(err)
	}
	refresh, appErr := h.authSvc.CreateRefreshSession(ctx, user.ID, h.refreshTTL())
	if appErr != nil {
		return nil, appErr
	}

	return &dto.AuthCallbackResp{
		Token:        token,
		RefreshToken: refresh,
		ExpiresIn:    int(h.accessTTL().Seconds()),
		User:         h.authSvc.UserResponse(user),
	}, nil
}

func usernameOf(user *model.UserProfile) string {
	if user == nil {
		return ""
	}
	if user.Username != nil && *user.Username != "" {
		return *user.Username
	}
	if user.Email != nil && *user.Email != "" {
		return *user.Email
	}
	return user.ID.String()
}

func (h *AuthHandler) accessTTL() time.Duration {
	if h.cfg != nil && h.cfg.AccessTokenTTL > 0 {
		return h.cfg.AccessTokenTTL
	}
	return 15 * time.Minute
}

func (h *AuthHandler) refreshTTL() time.Duration {
	if h.cfg != nil && h.cfg.RefreshTokenTTL > 0 {
		return h.cfg.RefreshTokenTTL
	}
	return 7 * 24 * time.Hour
}

func (h *AuthHandler) signJWT(userID uuid.UUID, username, role string, tokenVersion int) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":      userID.String(),
		"username": username,
		"role":     role,
		"iat":      now.Unix(),
		"exp":      now.Add(h.accessTTL()).Unix(),
		"jti":      uuid.NewString(),
		"ver":      tokenVersion,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(h.cfg.JWTSecret))
}

func (h *AuthHandler) oauthRedirectURI(provider string) string {
	// OAuth providers match redirect_uri exactly. A provider-specific override
	// lets the dev backend (e.g. 8081) register its own callback without
	// changing BackendURL for every other feature. The fallback keeps the
	// original single-BackendURL behaviour byte-for-byte.
	var override string
	switch provider {
	case "google":
		override = h.cfg.GoogleRedirectURI
	case "github":
		override = h.cfg.GitHubRedirectURI
	}
	if override != "" {
		return override
	}
	return fmt.Sprintf("%s/api/auth/%s/callback", h.cfg.BackendURL, provider)
}

func strPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func usernameForToken(email, fullName string, userID uuid.UUID) string {
	if email != "" {
		return email
	}
	if fullName != "" {
		return fullName
	}
	return userID.String()
}

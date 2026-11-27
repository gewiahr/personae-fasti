package handler

import (
	"fmt"
	"net/http"
	"time"

	"personae-fasti/internal/dto"
	"personae-fasti/internal/mapper"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
)

type AuthHandler struct {
	svc *service.AuthService
}

func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func refreshCookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{Name: "storyshard_refresh", Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode, Expires: expires}
}

func (h *AuthHandler) Refresh(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	cookie, err := req.Request.Cookie("storyshard_refresh")
	if err != nil {
		return e.NewApiError(http.StatusUnauthorized, "Авторизация не удалась. Войдите снова.")
	}
	player, tokens, err := h.svc.RefreshSession(req.Context, cookie.Value)
	if err != nil {
		return e.ErrToApiError(err)
	}
	loginInfo := mapper.FormLoginInfoResponse(fmt.Sprintf("Web %s", tokens.Access), player)
	loginInfo.SessionExt = tokens.SessionExt
	return httputils.Response{Status: http.StatusOK, Body: loginInfo, Cookies: []*http.Cookie{refreshCookie(tokens.Refresh, tokens.ExpiresAt)}, NoStore: true}
}

// LogInByToken handles GET /login (protected)
func (h *AuthHandler) LoginByToken(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	if req.Player == nil {
		return e.ErrToApiError(e.ErrNotFound)
	}

	loginInfo := mapper.FormLoginInfoResponse(req.Request.Header.Get("Authorization"), req.Player)
	return httputils.Response{Status: http.StatusOK, Body: loginInfo, NoStore: true}
}

func (h *AuthHandler) Logout(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	access := httputils.AuthorizationToken(req.Request)
	clearCookie := false
	if cookie, err := req.Request.Cookie("storyshard_refresh"); err == nil {
		revoked, err := h.svc.RevokeSession(req.Context, cookie.Value, access)
		if err != nil {
			return e.ErrToApiError(err)
		}
		clearCookie = revoked
	}
	if err := h.svc.LogoutToken(req.Context, access); err != nil {
		return e.ErrToApiError(err)
	}
	response := httputils.Response{Status: http.StatusOK, NoStore: true}
	if clearCookie {
		cookie := refreshCookie("", time.Unix(1, 0))
		cookie.MaxAge = -1
		response.Cookies = []*http.Cookie{cookie}
	}
	return response
}

// LogInByUsername handles GET /login/{username}
func (h *AuthHandler) LoginByUsername(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	username := req.Request.PathValue("username")

	available, err := h.svc.GetLoginUsernameAvailability(req.Context, username)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: struct {
		Available     bool   `json:"available"`
		CheckUsername string `json:"checkUsername"`
	}{
		Available:     available,
		CheckUsername: username,
	}}
}

// POST /login
func (h *AuthHandler) Login(req httputils.RequestData[dto.LoginRequest]) httputils.Responder {
	if req.Body.LoginSource != "Web" {
		return e.NewApiError(http.StatusPreconditionFailed, "wrong login source")
	}

	player, err := h.svc.AuthenticatePlayerWeb(req.Context, req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	tokens, err := h.svc.CreateSession(req.Context, player)
	if err != nil {
		return e.ErrToApiError(err)
	}

	loginInfo := mapper.FormLoginInfoResponse(fmt.Sprintf("Web %s", tokens.Access), player)
	loginInfo.SessionExt = tokens.SessionExt

	return httputils.Response{Status: http.StatusOK, Body: loginInfo, Cookies: []*http.Cookie{refreshCookie(tokens.Refresh, tokens.ExpiresAt)}, NoStore: true}
}

// SignUp handles POST /signup
func (h *AuthHandler) SignUp(req httputils.RequestData[dto.SignUpRequest]) httputils.Responder {
	player, err := h.svc.CreatePlayer(req.Context, req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	tokens, err := h.svc.CreateSession(req.Context, player)
	if err != nil {
		return e.ErrToApiError(err)
	}

	loginInfo := mapper.FormLoginInfoResponse(fmt.Sprintf("Web %s", tokens.Access), player)
	loginInfo.SessionExt = tokens.SessionExt
	return httputils.Response{Status: http.StatusOK, Body: loginInfo, Cookies: []*http.Cookie{refreshCookie(tokens.Refresh, tokens.ExpiresAt)}, NoStore: true}
}

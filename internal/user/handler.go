package user

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ticket-system/internal/auth"
	"github.com/ticket-system/internal/httpserver"
)

type Handler struct {
	store     *Store
	jwtSecret []byte
}

func NewHandler(store *Store, jwtSecret []byte) *Handler {
	return &Handler{store: store, jwtSecret: jwtSecret}
}

type authRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) RegisterHandler(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Email == "" || !strings.Contains(req.Email, "@") {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid email")
		return
	}
	if len(req.Password) < 6 {
		httpserver.WriteError(w, http.StatusBadRequest, "password must be at least 6 characters")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	u, err := h.store.CreateUser(r.Context(), req.Email, hash)
	if err != nil {
		if errors.Is(err, ErrEmailExists) {
			httpserver.WriteError(w, http.StatusConflict, "email already registered")
			return
		}
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, u)
}

func (h *Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	u, err := h.store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			httpserver.WriteError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if err := auth.CheckPassword(req.Password, u.PasswordHash); err != nil {
		httpserver.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := auth.GenerateToken(u.ID, h.jwtSecret, auth.TokenTTL)
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, map[string]string{"token": token})
}

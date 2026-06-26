package ticket

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ticket-system/internal/auth"
	"github.com/ticket-system/internal/httpserver"
)

type Handler struct {
	store *Store
}

func NewHandler(store *Store) *Handler {
	return &Handler{store: store}
}

type createTicketRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (h *Handler) CreateTicketHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req createTicketRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Title == "" {
		httpserver.WriteError(w, http.StatusBadRequest, "title is required")
		return
	}

	t, err := h.store.CreateTicket(r.Context(), userID, req.Title, req.Description)
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, t)
}

func (h *Handler) ListTicketsHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	tickets, err := h.store.ListTicketsByUser(r.Context(), userID)
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if tickets == nil {
		tickets = []*Ticket{}
	}

	httpserver.WriteJSON(w, http.StatusOK, tickets)
}

func (h *Handler) GetTicketHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id := r.PathValue("id")

	t, err := h.store.GetTicketByIDAndUser(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, ErrTicketNotFound) {
			httpserver.WriteError(w, http.StatusNotFound, "ticket not found")
			return
		}
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, t)
}

type updateStatusRequest struct {
	Status TicketStatus `json:"status"`
}

func (h *Handler) UpdateTicketStatusHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req updateStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !req.Status.IsValid() {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid status value")
		return
	}

	id := r.PathValue("id")

	existing, err := h.store.GetTicketByIDAndUser(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, ErrTicketNotFound) {
			httpserver.WriteError(w, http.StatusNotFound, "ticket not found")
			return
		}
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if !CanTransition(existing.Status, req.Status) {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid status transition")
		return
	}

	updated, err := h.store.UpdateTicketStatus(r.Context(), id, userID, req.Status)
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, updated)
}

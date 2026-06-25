package httpserver

import (
	"net/http"

	"github.com/ticket-system/internal/auth"
)

type Config struct {
	JWTSecret          []byte
	Register           http.HandlerFunc
	Login              http.HandlerFunc
	CreateTicket       http.HandlerFunc
	ListTickets        http.HandlerFunc
	GetTicket          http.HandlerFunc
	UpdateTicketStatus http.HandlerFunc
}

func NewRouter(cfg Config) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth)
	mux.HandleFunc("POST /auth/register", cfg.Register)
	mux.HandleFunc("POST /auth/login", cfg.Login)

	protected := auth.RequireAuth(cfg.JWTSecret)
	mux.Handle("POST /tickets", protected(http.HandlerFunc(cfg.CreateTicket)))
	mux.Handle("GET /tickets", protected(http.HandlerFunc(cfg.ListTickets)))
	mux.Handle("GET /tickets/{id}", protected(http.HandlerFunc(cfg.GetTicket)))
	mux.Handle("PATCH /tickets/{id}/status", protected(http.HandlerFunc(cfg.UpdateTicketStatus)))

	return mux
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

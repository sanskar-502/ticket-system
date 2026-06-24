package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	"github.com/ticket-system/internal/httpserver"
	"github.com/ticket-system/internal/ticket"
	"github.com/ticket-system/internal/user"
	_ "modernc.org/sqlite"
)

func main() {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data.db"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		log.Fatal(err)
	}

	if err := migrate(db); err != nil {
		log.Fatal(err)
	}

	userStore := user.NewStore(db)
	userHandler := user.NewHandler(userStore, []byte(jwtSecret))

	ticketStore := ticket.NewStore(db)
	ticketHandler := ticket.NewHandler(ticketStore)

	router := httpserver.NewRouter(httpserver.Config{
		JWTSecret:          []byte(jwtSecret),
		Register:           userHandler.RegisterHandler,
		Login:              userHandler.LoginHandler,
		CreateTicket:       ticketHandler.CreateTicketHandler,
		ListTickets:        ticketHandler.ListTicketsHandler,
		GetTicket:          ticketHandler.GetTicketHandler,
		UpdateTicketStatus: ticketHandler.UpdateTicketStatusHandler,
	})

	log.Printf("server starting on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, router))
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			created_at DATETIME NOT NULL
		);

		CREATE TABLE IF NOT EXISTS tickets (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id),
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'open',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		);
	`)
	return err
}

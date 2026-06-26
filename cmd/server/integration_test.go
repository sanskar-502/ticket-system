package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ticket-system/internal/auth"
	"github.com/ticket-system/internal/httpserver"
	"github.com/ticket-system/internal/ticket"
	"github.com/ticket-system/internal/user"
	_ "modernc.org/sqlite"
)

const testSecret = "test-secret-key"

func setupServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	db.SetMaxOpenConns(1)
	db.Exec(`PRAGMA foreign_keys = ON`)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}

	secret := []byte(testSecret)
	us := user.NewStore(db)
	uh := user.NewHandler(us, secret)
	ts := ticket.NewStore(db)
	th := ticket.NewHandler(ts)

	router := httpserver.NewRouter(httpserver.Config{
		JWTSecret:          secret,
		Register:           uh.RegisterHandler,
		Login:              uh.LoginHandler,
		CreateTicket:       th.CreateTicketHandler,
		ListTickets:        th.ListTicketsHandler,
		GetTicket:          th.GetTicketHandler,
		UpdateTicketStatus: th.UpdateTicketStatusHandler,
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func jsonRequest(t *testing.T, srv *httptest.Server, method, path string, body any, token string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func registerUser(t *testing.T, srv *httptest.Server, email, pass string) int {
	t.Helper()
	code, _ := jsonRequest(t, srv, "POST", "/auth/register",
		map[string]string{"email": email, "password": pass}, "")
	return code
}

func loginUser(t *testing.T, srv *httptest.Server, email, pass string) (string, int) {
	t.Helper()
	code, body := jsonRequest(t, srv, "POST", "/auth/login",
		map[string]string{"email": email, "password": pass}, "")
	if code != 200 {
		return "", code
	}
	var resp map[string]string
	json.Unmarshal(body, &resp)
	return resp["token"], code
}

func createTicket(t *testing.T, srv *httptest.Server, token, title, desc string) (string, int) {
	t.Helper()
	code, body := jsonRequest(t, srv, "POST", "/tickets",
		map[string]string{"title": title, "description": desc}, token)
	if code != 201 {
		return "", code
	}
	var resp map[string]any
	json.Unmarshal(body, &resp)
	return resp["id"].(string), code
}

func patchStatus(t *testing.T, srv *httptest.Server, token, ticketID, status string) (int, map[string]any) {
	t.Helper()
	code, body := jsonRequest(t, srv, "PATCH", "/tickets/"+ticketID+"/status",
		map[string]string{"status": status}, token)
	var resp map[string]any
	json.Unmarshal(body, &resp)
	return code, resp
}

func TestHappyPath(t *testing.T) {
	srv := setupServer(t)

	// register
	code := registerUser(t, srv, "alice@test.com", "secret123")
	if code != 201 {
		t.Fatalf("register: expected 201, got %d", code)
	}

	// login
	token, code := loginUser(t, srv, "alice@test.com", "secret123")
	if code != 200 {
		t.Fatalf("login: expected 200, got %d", code)
	}
	if token == "" {
		t.Fatal("login: got empty token")
	}

	// create ticket
	ticketID, code := createTicket(t, srv, token, "Bug report", "something broke")
	if code != 201 {
		t.Fatalf("create ticket: expected 201, got %d", code)
	}

	// list tickets
	code, body := jsonRequest(t, srv, "GET", "/tickets", nil, token)
	if code != 200 {
		t.Fatalf("list tickets: expected 200, got %d", code)
	}
	var tickets []map[string]any
	json.Unmarshal(body, &tickets)
	if len(tickets) != 1 {
		t.Fatalf("list tickets: expected 1, got %d", len(tickets))
	}

	// get ticket by id
	code, body = jsonRequest(t, srv, "GET", "/tickets/"+ticketID, nil, token)
	if code != 200 {
		t.Fatalf("get ticket: expected 200, got %d", code)
	}
	var tkt map[string]any
	json.Unmarshal(body, &tkt)
	if tkt["status"] != "open" {
		t.Fatalf("get ticket: expected status open, got %s", tkt["status"])
	}

	// open -> in_progress
	code, tkt = patchStatus(t, srv, token, ticketID, "in_progress")
	if code != 200 {
		t.Fatalf("open->in_progress: expected 200, got %d", code)
	}
	if tkt["status"] != "in_progress" {
		t.Fatalf("expected in_progress, got %s", tkt["status"])
	}

	// in_progress -> closed
	code, tkt = patchStatus(t, srv, token, ticketID, "closed")
	if code != 200 {
		t.Fatalf("in_progress->closed: expected 200, got %d", code)
	}
	if tkt["status"] != "closed" {
		t.Fatalf("expected closed, got %s", tkt["status"])
	}
}

func TestDuplicateEmail(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "dup@test.com", "secret123")
	code := registerUser(t, srv, "dup@test.com", "secret123")
	if code != 409 {
		t.Fatalf("duplicate email: expected 409, got %d", code)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "user@test.com", "correct")
	_, code := loginUser(t, srv, "user@test.com", "wrong!")
	if code != 401 {
		t.Fatalf("wrong password: expected 401, got %d", code)
	}
}

func TestLoginNonexistentEmail(t *testing.T) {
	srv := setupServer(t)
	_, code := loginUser(t, srv, "nobody@test.com", "whatever")
	if code != 401 {
		t.Fatalf("nonexistent email: expected 401, got %d", code)
	}
}

func TestNoAuthHeader(t *testing.T) {
	srv := setupServer(t)
	code, _ := jsonRequest(t, srv, "GET", "/tickets", nil, "")
	if code != 401 {
		t.Fatalf("no auth: expected 401, got %d", code)
	}
}

func TestGarbageToken(t *testing.T) {
	srv := setupServer(t)
	code, _ := jsonRequest(t, srv, "GET", "/tickets", nil, "not.a.real.token")
	if code != 401 {
		t.Fatalf("garbage token: expected 401, got %d", code)
	}
}

func TestCrossUserGetTicket(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "alice@test.com", "secret123")
	registerUser(t, srv, "bob@test.com", "secret456")
	tokenA, _ := loginUser(t, srv, "alice@test.com", "secret123")
	tokenB, _ := loginUser(t, srv, "bob@test.com", "secret456")

	ticketID, _ := createTicket(t, srv, tokenA, "Alice only", "private")

	code, _ := jsonRequest(t, srv, "GET", "/tickets/"+ticketID, nil, tokenB)
	if code != 404 {
		t.Fatalf("cross-user GET: expected 404, got %d", code)
	}
}

func TestCrossUserPatchStatus(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "alice@test.com", "secret123")
	registerUser(t, srv, "bob@test.com", "secret456")
	tokenA, _ := loginUser(t, srv, "alice@test.com", "secret123")
	tokenB, _ := loginUser(t, srv, "bob@test.com", "secret456")

	ticketID, _ := createTicket(t, srv, tokenA, "Alice only", "private")

	code, _ := patchStatus(t, srv, tokenB, ticketID, "in_progress")
	if code != 404 {
		t.Fatalf("cross-user PATCH: expected 404, got %d", code)
	}

	// confirm unchanged
	code, resp := jsonRequest(t, srv, "GET", "/tickets/"+ticketID, nil, tokenA)
	if code != 200 {
		t.Fatalf("expected 200, got %d", code)
	}
	var tkt map[string]any
	json.Unmarshal(resp, &tkt)
	if tkt["status"] != "open" {
		t.Fatalf("ticket should still be open, got %s", tkt["status"])
	}
}

func TestClosedToOpen(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "u@test.com", "secret123")
	token, _ := loginUser(t, srv, "u@test.com", "secret123")
	id, _ := createTicket(t, srv, token, "T", "")

	patchStatus(t, srv, token, id, "in_progress")
	patchStatus(t, srv, token, id, "closed")

	code, _ := patchStatus(t, srv, token, id, "open")
	if code != 400 {
		t.Fatalf("closed->open: expected 400, got %d", code)
	}
}

func TestOpenToClosedSkip(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "u@test.com", "secret123")
	token, _ := loginUser(t, srv, "u@test.com", "secret123")
	id, _ := createTicket(t, srv, token, "T", "")

	code, _ := patchStatus(t, srv, token, id, "closed")
	if code != 400 {
		t.Fatalf("open->closed: expected 400, got %d", code)
	}
}

func TestSameStatusNoop(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "u@test.com", "secret123")
	token, _ := loginUser(t, srv, "u@test.com", "secret123")
	id, _ := createTicket(t, srv, token, "T", "")

	code, _ := patchStatus(t, srv, token, id, "open")
	if code != 400 {
		t.Fatalf("open->open: expected 400, got %d", code)
	}
}

func TestInvalidStatusString(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "u@test.com", "secret123")
	token, _ := loginUser(t, srv, "u@test.com", "secret123")
	id, _ := createTicket(t, srv, token, "T", "")

	code, resp := patchStatus(t, srv, token, id, "done")
	if code != 400 {
		t.Fatalf("invalid status: expected 400, got %d", code)
	}
	if resp["error"] != "invalid status value" {
		t.Fatalf("expected 'invalid status value', got '%s'", resp["error"])
	}
}

func TestRegisterMalformedJSON(t *testing.T) {
	srv := setupServer(t)
	code, _ := jsonRequest(t, srv, "POST", "/auth/register", nil, "")
	// send raw garbage instead of json.Marshal'd body
	req, _ := http.NewRequest("POST", srv.URL+"/auth/register", bytes.NewReader([]byte("{not json")))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_ = code
	if resp.StatusCode != 400 {
		t.Fatalf("malformed JSON: expected 400, got %d", resp.StatusCode)
	}
}

func TestRegisterValidationFailures(t *testing.T) {
	srv := setupServer(t)

	// empty email
	code, _ := jsonRequest(t, srv, "POST", "/auth/register",
		map[string]string{"email": "", "password": "secret123"}, "")
	if code != 400 {
		t.Fatalf("empty email: expected 400, got %d", code)
	}

	// email without @
	code, _ = jsonRequest(t, srv, "POST", "/auth/register",
		map[string]string{"email": "bademail", "password": "secret123"}, "")
	if code != 400 {
		t.Fatalf("email without @: expected 400, got %d", code)
	}

	// short password
	code, _ = jsonRequest(t, srv, "POST", "/auth/register",
		map[string]string{"email": "a@b.com", "password": "short"}, "")
	if code != 400 {
		t.Fatalf("short password: expected 400, got %d", code)
	}
}

func TestWrongSecretToken(t *testing.T) {
	srv := setupServer(t)

	// mint a token with a completely different secret than testSecret
	wrongSecret := []byte("this-is-NOT-the-server-secret")
	fakeToken, err := auth.GenerateToken("fake-user-id", wrongSecret, auth.TokenTTL)
	if err != nil {
		t.Fatal(err)
	}

	code, _ := jsonRequest(t, srv, "GET", "/tickets", nil, fakeToken)
	if code != 401 {
		t.Fatalf("wrong-secret token: expected 401, got %d", code)
	}
}

func TestEmptyTicketListNotNull(t *testing.T) {
	srv := setupServer(t)
	registerUser(t, srv, "fresh@test.com", "secret123")
	token, _ := loginUser(t, srv, "fresh@test.com", "secret123")

	code, body := jsonRequest(t, srv, "GET", "/tickets", nil, token)
	if code != 200 {
		t.Fatalf("expected 200, got %d", code)
	}

	raw := string(bytes.TrimSpace(body))
	if raw != "[]" {
		t.Fatalf("expected raw body to be [], got %q", raw)
	}
}

# Ticket System API

## Overview
This is a robust, minimal, and idiomatic Go backend API for managing support tickets. It provides secure user authentication via JWT and bcrypt, and allows users to create, view, and manage the status lifecycle of their own tickets. The system enforces strict data isolation so users can never access or modify each other's tickets, and it uses a pure-Go SQLite driver for portable, lightweight persistence.

## Local Run

To build and run this project locally using Docker, execute the following commands. These steps utilize a multi-stage Dockerfile that produces an ultra-lean static runtime image.

```bash
# Build the Docker image
docker build -t ticket-system .

# Run the container (JWT_SECRET must be passed explicitly)
docker run -p 8080:8080 -e JWT_SECRET=<your-secret-here> ticket-system

# Verify the server is healthy
curl http://localhost:8080/health
```

## API Reference

| Method | Path                       | Auth Required | Request Body Shape                                | Response Body Shape                                                                                 | Status Codes           |
|--------|----------------------------|---------------|---------------------------------------------------|-----------------------------------------------------------------------------------------------------|------------------------|
| GET    | `/health`                  | No            | *None*                                            | `{"status": "ok"}`                                                                                  | 200                    |
| POST   | `/auth/register`           | No            | `{"email":"...", "password":"..."}`               | `{"id":"...", "email":"..."}`                                                                       | 201, 400, 409          |
| POST   | `/auth/login`              | No            | `{"email":"...", "password":"..."}`               | `{"token":"..."}`                                                                                   | 200, 400, 401          |
| POST   | `/tickets`                 | **Yes**       | `{"title":"...", "description":"..."}`            | `{"id":"...", "user_id":"...", "title":"...", "description":"...", "status":"open", ...}`           | 201, 400, 401, 500     |
| GET    | `/tickets`                 | **Yes**       | *None*                                            | `[{"id":"...", ...}, ...]` *(Empty array `[]` if none, never `null`)*                               | 200, 401, 500          |
| GET    | `/tickets/{id}`            | **Yes**       | *None*                                            | `{"id":"...", ...}`                                                                                 | 200, 401, 404, 500     |
| PATCH  | `/tickets/{id}/status`     | **Yes**       | `{"status":"in_progress"}` or `{"status":"closed"}`| `{"id":"...", "status":"in_progress", ...}`                                                         | 200, 400, 401, 404, 500|

## Deployed URL
- Base URL: `https://ticket-system-spx4.onrender.com`
- Health check: `https://ticket-system-spx4.onrender.com/health`

## Assumptions
- **Ownership Isolation:** Ticket ownership violations (such as `GET /tickets/{id}` and `PATCH /tickets/{id}/status` on another user's ticket) return `404 Not Found`, not `403 Forbidden`, to avoid revealing whether the target resource exists.
- **Strict Linear Transitions:** Status transitions are strictly linear (`open` -> `in_progress` -> `closed` only). Skipping a step (`open` -> `closed` directly) or moving backward is rejected as an invalid transition (`400 Bad Request`).
- **No-op Transitions:** Setting a ticket's status to its current value is treated as an invalid transition, not a silent no-op success (`400 Bad Request`).
- **Login Privacy:** Login failures return a generic `401 Unauthorized` with identical error phrasing for both "wrong password" and "nonexistent email" to prevent email enumeration attacks.
- **JWT Integrity:** `ParseToken` strictly enforces the `jwt.SigningMethodHMAC` signing algorithm instead of trusting the token header, preventing algorithm spoofing attacks. It also guarantees token expiration claims are present.
- **Storage Choice:** SQLite (via a pure-Go driver without CGO dependencies) was chosen over in-memory storage for persistence across restarts, and over Postgres to avoid unnecessary deployment complexity for the current scope. The database schema enforces unique email constraints natively.
- **Data Persistence:** The SQLite database file is stored on local disk (by default `/app/data.db`) and does not persist across container restarts or redeploys unless the hosting platform (e.g., Render) provisions a persistent disk volume. For this assignment's scope, this ephemeral persistence is an accepted trade-off.

## Environment Variables
The application is configured using environment variables. See the included `.env.example` file for placeholders:

```env
# The secret key used to sign JSON Web Tokens (MUST be provided)
JWT_SECRET=your-super-secret-key-here

# The path to the SQLite database file (defaults to ./data.db if omitted)
DB_PATH=./data.db

# The port the HTTP server will listen on (defaults to 8080 if omitted)
PORT=8080
```

**Note on `JWT_SECRET` and Local Testing:**
If `JWT_SECRET` is unset, the server will intentionally `log.Fatal` and fail to start. Failing fast on missing secrets is a deliberate security choice, rather than silently falling back to a hardcoded insecure key. Because of this, our local `docker run` command explicitly includes the `-e JWT_SECRET=...` flag, even though the assignment's example local run command omits it. While the `/health` endpoint itself requires no authentication and functions perfectly regardless of the secret, the overall backend process requires a real secret at startup to safely serve the authenticated routes.

## Note on free-tier hosting
If deployed on Render's free tier, the first request after 15 minutes of inactivity may take 30-60 seconds to respond due to a cold start. This is a platform characteristic of free-tier spin-downs, not an application defect.

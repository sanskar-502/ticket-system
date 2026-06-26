# Stage 1: Build the binary
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum first to leverage layer caching for dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the source code
COPY . .

# Build the binary with CGO disabled for a static build
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o ticket-system ./cmd/server

# Stage 2: Create the minimal runtime image
FROM alpine:latest

WORKDIR /app

# Copy the compiled binary from the builder stage
COPY --from=builder /app/ticket-system .

# Set a sensible default for the port (JWT_SECRET must be provided at runtime)
ENV PORT=8080
ENV DB_PATH=/app/data.db

EXPOSE 8080

ENTRYPOINT ["./ticket-system"]

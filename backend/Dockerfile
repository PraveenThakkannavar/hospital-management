# Stage 1: Builder
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Copy dependency files first to leverage Docker layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and compile a static binary
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o hospital-app .

# Stage 2: Production Runtime
FROM alpine:3.22

# Install wget for Docker container healthchecks and create a non-root user
RUN apk --no-cache add wget && \
    addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Copy only the compiled binary from the builder stage
COPY --from=builder /app/hospital-app .
RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080

CMD ["./hospital-app"]

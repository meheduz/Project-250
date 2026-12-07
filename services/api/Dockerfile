# Build from the repository root so the migrations and the scheduler module
# (used for request validation) can be included:
#   docker build -f services/api/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src/services/api
COPY services/scheduler/go.mod services/scheduler/go.sum /src/services/scheduler/
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/scheduler/ /src/services/scheduler/
COPY services/api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/campusflow-api ./cmd/api

# Distroless: no shell or package manager, runs as an unprivileged user.
# Health checks use "campusflow-api healthcheck".
FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/campusflow-api /usr/local/bin/campusflow-api
COPY db/migrations /app/db/migrations
ENV CAMPUSFLOW_MIGRATIONS_DIR=/app/db/migrations
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/campusflow-api"]

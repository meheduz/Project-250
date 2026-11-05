# Build from the repository root so the migrations and the scheduler module
# (used for request validation) can be included:
#   docker build -f services/api/Dockerfile .
FROM golang:1.23-alpine AS build
WORKDIR /src/services/api
COPY services/scheduler/go.mod services/scheduler/go.sum /src/services/scheduler/
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/scheduler/ /src/services/scheduler/
COPY services/api/ ./
RUN CGO_ENABLED=0 go build -o /out/campusflow-api ./cmd/api

FROM alpine:3.20
RUN adduser -D -u 10001 campusflow
WORKDIR /app
COPY --from=build /out/campusflow-api /usr/local/bin/campusflow-api
COPY db/migrations /app/db/migrations
ENV CAMPUSFLOW_MIGRATIONS_DIR=/app/db/migrations
USER campusflow
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/campusflow-api"]

# Timetable generation worker. Build from the repository root:
#   docker build -f services/scheduler/Dockerfile .
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY services/scheduler/go.mod services/scheduler/go.sum ./
RUN go mod download
COPY services/scheduler/ ./
RUN CGO_ENABLED=0 go build -o /out/campusflow-worker ./cmd/worker

FROM alpine:3.20
RUN adduser -D -u 10001 campusflow
COPY --from=build /out/campusflow-worker /usr/local/bin/campusflow-worker
USER campusflow
ENTRYPOINT ["/usr/local/bin/campusflow-worker"]

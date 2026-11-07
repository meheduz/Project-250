# Timetable generation worker. Build from the repository root:
#   docker build -f services/scheduler/Dockerfile .
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY services/scheduler/go.mod services/scheduler/go.sum ./
RUN go mod download
COPY services/scheduler/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/campusflow-worker ./cmd/worker

# Distroless: no shell or package manager, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/campusflow-worker /usr/local/bin/campusflow-worker
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/campusflow-worker"]

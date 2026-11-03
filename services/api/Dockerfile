FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN go build -o /out/campusflow-api ./cmd/api

FROM alpine:3.20
RUN adduser -D -u 10001 campusflow
USER campusflow
COPY --from=build /out/campusflow-api /usr/local/bin/campusflow-api
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/campusflow-api"]

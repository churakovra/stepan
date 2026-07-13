# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -trimpath \
    -ldflags="-s -w" -o /out/stepan ./cmd/stepan

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/stepan /stepan
USER nonroot:nonroot
ENTRYPOINT ["/stepan"]

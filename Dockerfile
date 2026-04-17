# syntax=docker/dockerfile:1.7

FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/smtp2cf ./cmd/smtp2cf

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/smtp2cf /app/smtp2cf
COPY --from=build /src/config.example.yaml /app/config.yaml
EXPOSE 2525
USER nonroot:nonroot
ENTRYPOINT ["/app/smtp2cf", "-config", "/app/config.yaml"]

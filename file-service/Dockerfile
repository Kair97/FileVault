# ─── file-service ─────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/file-service ./file-service
# Pre-create the storage dir so the mounted named volume inherits nonroot
# ownership (65532 = distroless nonroot uid) and is writable at runtime.
RUN mkdir -p /storage

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/file-service /file-service
COPY --from=build --chown=65532:65532 /storage /storage
USER nonroot:nonroot
ENTRYPOINT ["/file-service"]

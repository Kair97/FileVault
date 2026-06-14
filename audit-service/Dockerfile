# ─── audit-service ────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/audit-service ./audit-service

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/audit-service /audit-service
USER nonroot:nonroot
ENTRYPOINT ["/audit-service"]

# ─── conflict-service ─────────────────────────────────────────────────────
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/conflict-service ./conflict-service

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/conflict-service /conflict-service
USER nonroot:nonroot
ENTRYPOINT ["/conflict-service"]

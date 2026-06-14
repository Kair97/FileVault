# ─── api-gateway ──────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api-gateway ./api-gateway

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/api-gateway /app/api-gateway
COPY frontend /app/frontend
ENV FRONTEND_DIR=/app/frontend
USER nonroot:nonroot
ENTRYPOINT ["/app/api-gateway"]

# syntax=docker/dockerfile:1

# ---- frontend build ----
FROM node:22-alpine AS frontend
WORKDIR /fe
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# ---- backend build ----
FROM golang:1.26-alpine AS backend
WORKDIR /be
RUN apk add --no-cache git
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /out/cmsrank .

# ---- runtime ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend /out/cmsrank /app/cmsrank
COPY --from=frontend /fe/dist /app/dist
ENV ADDR=:8080 \
    DATA_DIR=/app/data \
    FRONTEND_DIST=/app/dist \
    DEV=0
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/app/cmsrank"]
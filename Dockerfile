# syntax=docker/dockerfile:1

# Build stage
FROM golang:1.27-alpine AS build
WORKDIR /src
# go.sum appears with the first dependency (Milestone 1). The wildcard copies it then.
COPY go.* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

# Run stage: no shell, no package manager, runs as a non-root user.
FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/gateway /app/gateway
COPY prompts/ /app/prompts/
ENV LISTEN_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]

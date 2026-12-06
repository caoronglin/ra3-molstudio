# Multi-stage minimal container for RA3·MolStudio v4.1
FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY services/mol-core-go ./services/mol-core-go
WORKDIR /src/services/mol-core-go
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/ra3-molstudio ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/ra3-molstudio /ra3-molstudio
EXPOSE 8080
ENTRYPOINT ["/ra3-molstudio", "-addr", ":8080"]

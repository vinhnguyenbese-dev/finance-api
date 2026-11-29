# syntax=docker/dockerfile:1

# ---- build stage: full Go toolchain, thrown away after the build ----
FROM golang:1.27-alpine AS build
WORKDIR /src

# Download modules first: this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0 gives a static binary with no libc dependency, so it runs on
# an image that has no C library at all. -s -w strips debug info (smaller).
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# ---- run stage: only the binary, CA certificates and a non-root user ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/api"]

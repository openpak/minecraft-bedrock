# syntax=docker/dockerfile:1
# Minecraft Bedrock services backend (bedrockd).
# Plain HTTP/WS on 23590 behind nx-baas/Traefik; /healthz + internal erasure on 23591.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN GOWORK=off go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/bedrockd ./cmd/bedrockd

FROM gcr.io/distroless/static@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a
COPY --from=build /out/bedrockd /bedrockd
USER nonroot:nonroot
ENV BEDROCK_STORAGE_DIR=/app/data
EXPOSE 23590 23591
ENTRYPOINT ["/bedrockd"]

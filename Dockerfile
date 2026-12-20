# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/kubepulse-agent ./cmd/agent

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/kubepulse-agent /kubepulse-agent
USER 65532:65532
ENTRYPOINT ["/kubepulse-agent"]

FROM golang:1.24-alpine AS builder

WORKDIR /data/workspace

ARG GOPROXY=https://proxy.golang.org,direct

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -o "bin/video-server" "github.com/silky1313/apollo/video-server/cmd"

FROM alpine:3.21

RUN apk add --no-cache ca-certificates ffmpeg

WORKDIR /data/workspace/video-server

COPY --chown=65534:0 video-server/config.yaml .
COPY --chown=65534:0 locales ./locales
COPY --chown=65534:0 --from=builder /data/workspace/bin/video-server .

USER 65534

EXPOSE 8080
CMD ["/data/workspace/video-server/video-server"]

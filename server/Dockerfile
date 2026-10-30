FROM golang:1.24-alpine AS builder

WORKDIR /data/workspace

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -o "bin/apollo-server" "github.com/silky1313/apollo/server/cmd"

FROM alpine:3.21

RUN apk add --no-cache ca-certificates

WORKDIR /data/workspace/server

COPY --chown=65534:0 server/config.yaml .
COPY --chown=65534:0 locales ./locales
COPY --chown=65534:0 --from=builder /data/workspace/bin/apollo-server .

USER 65534

EXPOSE 8080
CMD ["/data/workspace/server/apollo-server"]

FROM ghcr.io/zoriya/ffmpeg:v8.0.4-dev AS build
COPY --from=golang:1.24.4 /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"

WORKDIR /src

ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

COPY go.mod go.sum ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -o /out/video-server github.com/silky1313/apollo/video-server/cmd

FROM ghcr.io/zoriya/ffmpeg:v8.0.4

WORKDIR /data/workspace/video-server

COPY video-server/config.yaml .
COPY locales ./locales
COPY --from=build /out/video-server .

EXPOSE 8080
# 基础镜像的入口是 ffmpeg。清掉之后才由 video-server 启动，并在 PATH 里调用这份 ffmpeg。
ENTRYPOINT []
CMD ["./video-server"]

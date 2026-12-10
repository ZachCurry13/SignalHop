# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY web ./web
# hls.js is bundled into the binary so viewers need no internet; the checksum pins the exact file.
ARG HLSJS_VERSION=1.7.5
ADD --checksum=sha256:99a4302fc2142d36c221ab34a88a0804efe1f4670b4420da8e2a712f4f77d85a \
    https://cdn.jsdelivr.net/npm/hls.js@${HLSJS_VERSION}/dist/hls.min.js web/vendor/hls.min.js
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /signalhop .

FROM alpine:3.25
RUN apk add --no-cache ffmpeg
COPY --from=build /signalhop /usr/local/bin/signalhop
# Any UID/GID works; override with `user:` in compose.
USER 1000:1000
ENV PORT=8080 HLS_DIR=/tmp/hls
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["signalhop"]

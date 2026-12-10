# syntax=docker/dockerfile:1
# The Go build runs on the build machine's own CPU and cross-compiles for each target.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY web ./web
# hls.js is bundled into the binary so viewers need no internet; the checksum pins the exact file.
ARG HLSJS_VERSION=1.7.5
ADD --checksum=sha256:99a4302fc2142d36c221ab34a88a0804efe1f4670b4420da8e2a712f4f77d85a \
    https://cdn.jsdelivr.net/npm/hls.js@${HLSJS_VERSION}/dist/hls.min.js web/vendor/hls.min.js
# The release tag's version, shown in the page and the log; "dev" for builds by hand.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /signalhop .

FROM alpine:3.25
# GPU drivers for optional hardware encoding: AMD (mesa) everywhere, Intel on x86-64 only.
RUN apk add --no-cache ffmpeg mesa-va-gallium && \
    if [ "$(apk --print-arch)" = "x86_64" ]; then apk add --no-cache intel-media-driver libva-intel-driver; fi
COPY --from=build /signalhop /usr/local/bin/signalhop
# Any UID/GID works; override with `user:` in compose.
USER 1000:1000
ENV PORT=8080 HLS_DIR=/tmp/hls
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["signalhop"]

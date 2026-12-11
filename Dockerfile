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

# Built-in Whisper for AI captions: whisper.cpp's command-line program, with Vulkan for
# Intel and AMD GPUs. x86-64 only: compiling it for ARM under emulation takes too long,
# so ARM images use a Whisper server instead. The checksum pins the exact source.
FROM alpine:3.25 AS whisper
ARG TARGETARCH
ARG WHISPER_VERSION=1.9.6
ADD --checksum=sha256:7ab15dc88022d2425ad94dcffd8abbf1b6d7018089b4e48d6b40780738e0b445 \
    https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v${WHISPER_VERSION}.tar.gz /whisper.tar.gz
RUN mkdir /out && if [ "$TARGETARCH" = amd64 ]; then \
      apk add --no-cache build-base cmake linux-headers vulkan-loader-dev vulkan-headers shaderc spirv-headers && \
      tar xzf /whisper.tar.gz && cd "whisper.cpp-${WHISPER_VERSION}" && \
      cmake -B build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_VULKAN=ON \
        -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_SDL2=OFF && \
      cmake --build build -j"$(nproc)" --target whisper-cli && \
      install -m 755 build/bin/whisper-cli /out/; \
    fi

FROM alpine:3.25
# GPU drivers for optional hardware encoding: AMD (mesa) everywhere, Intel on x86-64 only,
# plus Vulkan for the built-in Whisper there.
RUN apk add --no-cache ffmpeg mesa-va-gallium && \
    if [ "$(apk --print-arch)" = "x86_64" ]; then \
      apk add --no-cache intel-media-driver libva-intel-driver vulkan-loader mesa-vulkan-intel mesa-vulkan-ati libstdc++ libgomp; \
    fi
COPY --from=whisper /out/ /usr/local/bin/
COPY --from=build /signalhop /usr/local/bin/signalhop
# Any UID/GID works; override with `user:` in compose.
USER 1000:1000
ENV PORT=8080 HLS_DIR=/tmp/hls
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["signalhop"]

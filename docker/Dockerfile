# Copyright (c) 2026 Adrian Voss
# SPDX-License-Identifier: MIT
#
# Slackoff with the agents' workspace, in one image.
#
# Inside: the app, Claude Code, Codex and the Gemini CLI, git, and what an agent needs to
# look at its own work: Chromium and Firefox (through Playwright), a virtual
# display and ffmpeg for recordings. Also whisper.cpp and a speech model, so
# a voice message becomes text inside the container and goes nowhere else.
# Not inside: any sign-in, any key, any way to push. You sign the agents in
# yourself, once, from the app's page or inside the running container
# (see compose.yaml).
#
# Build from the repository root:
#   docker build -f docker/Dockerfile -t slackoff .
# A larger speech model hears better and is slower. To take another one, name
# it and the checksum its publisher gives for it:
#   docker build --build-arg VOICE_MODEL=small --build-arg VOICE_MODEL_SHA256=<sha256> ...

ARG GO_VERSION=1.26
ARG NODE_VERSION=22

FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/vossforge/slackoff/internal/app.Version=${VERSION}" \
      -o /out/slackoff ./cmd/slackoff \
 && go run ./tools/notices > /out/THIRD_PARTY_LICENSES.txt

# Speech to text: the program is built from its source at a named release,
# for any processor of the kind and not only the one that builds the image,
# and the model file is taken only if it is the file that was meant.
FROM debian:bookworm AS voice
ARG WHISPER_VERSION=v1.9.6
ARG VOICE_MODEL=base
ARG VOICE_MODEL_SHA256=60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe
RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential ca-certificates cmake curl git \
 && rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "${WHISPER_VERSION}" https://github.com/ggml-org/whisper.cpp /whisper \
 && cmake -S /whisper -B /whisper/build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
      -DGGML_NATIVE=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF \
 && cmake --build /whisper/build --target whisper-cli -j "$(nproc)" \
 && install -D /whisper/build/bin/whisper-cli /out/whisper-cli \
 && cp /whisper/LICENSE /out/whisper.cpp-LICENSE
RUN curl -fsSL -o /out/ggml-voice.bin "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-${VOICE_MODEL}.bin" \
 && echo "${VOICE_MODEL_SHA256}  /out/ggml-voice.bin" | sha256sum -c -

FROM node:${NODE_VERSION}-bookworm
ENV DEBIAN_FRONTEND=noninteractive \
    PLAYWRIGHT_BROWSERS_PATH=/opt/browsers

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl ffmpeg fonts-liberation git jq libgomp1 procps python3 \
      ripgrep sudo tini unzip xauth xvfb \
 && rm -rf /var/lib/apt/lists/*

# The agents, at the versions the app was tried with, and the browsers with
# the system libraries they need. Another version: --build-arg CODEX_VERSION=...
ARG CLAUDE_CODE_VERSION=2.1.337
ARG CODEX_VERSION=0.174.0
ARG GEMINI_CLI_VERSION=0.72.0
RUN npm install -g "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}" "@openai/codex@${CODEX_VERSION}" \
      "@google/gemini-cli@${GEMINI_CLI_VERSION}" playwright \
 && playwright install --with-deps chromium firefox \
 && chmod -R a+rX /opt/browsers \
 && rm -rf /var/lib/apt/lists/* /root/.npm

# One user for the app and the agents. It may install system packages, so
# an agent can add an emulator or another test tool to its own workspace;
# the container is the wall, not this user. Nothing of the host is mounted
# except what compose.yaml names.
RUN useradd --create-home --home-dir /agent --shell /bin/bash --uid 1001 agent \
 && printf 'agent ALL=(root) NOPASSWD: /usr/bin/apt-get, /usr/bin/apt, /usr/bin/dpkg\n' > /etc/sudoers.d/agent \
 && chmod 0440 /etc/sudoers.d/agent \
 && mkdir -p /data /repos /backup \
 && chown agent:agent /data /repos /backup \
 && chmod 0700 /data /backup \
 && install -d -o agent -g agent -m 0700 /agent/.aws /agent/.aws/cli /agent/.aws/cli/cache /agent/.aws/sso /agent/.aws/sso/cache \
 && install -d -o agent -g agent -m 0755 /agent/.config /agent/.cache

# The folders above are made here, owned by agent, because a file mounted
# into one of them (~/.aws/config, a folder in ~/.aws/sso/cache) makes
# Docker create the missing parent folders owned by root. The tools there
# could not then write their own caches: the AWS CLI fails every call after
# a sign-in. A fresh agent volume gets them from the image; an older one is
# fixed once, see "Files mounted into the agent's home" in
# docs/configuration.md.

COPY --from=build /out/slackoff /usr/local/bin/slackoff
# The Go toolchain, so that Apply can build the app from its own code (-source)
# without a new image. Its caches live on the data volume.
COPY --from=build /usr/local/go /usr/local/go
COPY docker/record-screen /usr/local/bin/record-screen
COPY LICENSE /usr/share/doc/slackoff/LICENSE
COPY --from=build /out/THIRD_PARTY_LICENSES.txt /usr/share/doc/slackoff/THIRD_PARTY_LICENSES.txt
COPY --from=voice /out/whisper-cli /usr/local/bin/whisper-cli
COPY --from=voice /out/ggml-voice.bin /opt/voice/ggml-voice.bin
COPY --from=voice /out/whisper.cpp-LICENSE /usr/share/doc/slackoff/whisper.cpp-LICENSE
RUN chmod 0755 /usr/local/bin/record-screen /usr/local/bin/whisper-cli

# Agents finish with local commits, and git refuses to commit without a name.
# This one says the commit was made in the container; your own, set with
# `git config --global` inside it, is kept in /agent and wins. The folders
# mounted at /repos belong to your user on the host, not to this one.
RUN git config --system user.name "Slackoff agent" \
 && git config --system user.email "agent@slackoff.invalid" \
 && git config --system init.defaultBranch main \
 && git config --system safe.directory '*'

LABEL org.opencontainers.image.title="Slackoff" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/vossforge/slackoff"

USER agent
ENV HOME=/agent \
    PATH=/usr/local/go/bin:$PATH \
    GOTOOLCHAIN=local
WORKDIR /agent
VOLUME ["/data", "/agent"]
EXPOSE 7878

# The app listens on the container's addresses; compose.yaml publishes the
# port to 127.0.0.1 of the host only. -supervise starts the program applied
# from the app's own code when there is one, and goes back to the one before
# when it does not start.
ENTRYPOINT ["/usr/bin/tini", "--", "slackoff", "-supervise", "-in-container", "-addr", "0.0.0.0:7878", "-data", "/data", "-key-file", "-repos", "/repos", "-backup-dir", "/backup", "-voice-model", "/opt/voice/ggml-voice.bin"]

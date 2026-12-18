# versions are passed by CI from go.mod and .nvmrc; the defaults only matter
# for plain local `docker build`
ARG NODE_VERSION=24
ARG GO_VERSION=1.25

FROM --platform=$BUILDPLATFORM node:${NODE_VERSION} AS frontend

ARG KOITO_VERSION
ENV VITE_KOITO_VERSION=$KOITO_VERSION
ENV BUILD_TARGET=docker
ENV PNPM_HOME=/pnpm
ENV PATH=$PNPM_HOME:$PATH

WORKDIR /app

# corepack reads the pinned version from package.json, so it is not repeated here
RUN corepack enable

# manifests only first: a source change must not invalidate node_modules
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/package.json
COPY apps/docs/package.json apps/docs/package.json
RUN pnpm install --frozen-lockfile --filter @koito/web...

COPY apps/web ./apps/web
RUN pnpm --filter @koito/web build

RUN find ./apps/web/build/client -type f \( -name "*.js" -o -name "*.css" -o -name "*.html" -o -name "*.svg" \) -exec gzip -k -9 {} \;

FROM golang:${GO_VERSION} AS backend

ARG KOITO_VERSION
ENV CGO_ENABLED=1
ENV GOOS=linux

WORKDIR /app

RUN apt-get update && \
	apt-get install -y libvips-dev pkg-config && \
	rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -ldflags "-X main.Version=$KOITO_VERSION" -o app ./cmd/api


FROM debian:bookworm-slim AS final

WORKDIR /app

RUN apt-get update && \
	apt-get install -y libvips42  && \
	rm -rf /var/lib/apt/lists/*

COPY --from=backend /app/app ./app
COPY --from=frontend /app/apps/web/build ./apps/web/build
COPY ./apps/web/public ./apps/web/public
COPY ./assets ./assets
COPY ./db ./db

EXPOSE 4110

ENTRYPOINT ["./app"]

# The build stages run on the build machine and cross-compile, so a multi-platform build
# emulates only the final stage.
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM node:22-alpine AS jsruntime
WORKDIR /src/jsruntime
COPY jsruntime/package.json jsruntime/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY jsruntime/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG VERSION=dev TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
COPY --from=jsruntime /src/jsruntime/dist ./jsruntime/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X github.com/profoundpanda/postview/internal/version.Version=${VERSION}" -o /out/postview ./cmd/postview

FROM alpine:3.22
# Build with --build-arg WITH_OFFICE=true to preview .pptx decks in the browser
# (adds LibreOffice, roughly 500 MB).
ARG WITH_OFFICE=false
RUN apk add --no-cache ca-certificates tzdata \
 && if [ "$WITH_OFFICE" = "true" ]; then apk add --no-cache libreoffice font-noto ttf-dejavu; fi \
 && adduser -D -u 10001 postview && mkdir /data && chown postview /data
COPY --from=build /out/postview /usr/local/bin/postview
USER postview
ENV POSTVIEW_DATA_DIR=/data POSTVIEW_LISTEN=:8080 POSTVIEW_INTERNAL_LISTEN=:8081
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
STOPSIGNAL SIGTERM
ENTRYPOINT ["postview"]
CMD ["serve"]

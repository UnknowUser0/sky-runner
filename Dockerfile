# Image controller. Binary statis di atas scratch: tanpa shell, tanpa package manager.
# UI web (Svelte + Bun) dibangun dulu; hasilnya di-embed ke binary controller.
FROM oven/bun:1.4-alpine AS ui
WORKDIR /src/ui
COPY ui/package.json ui/bun.lock ./
RUN bun install --frozen-lockfile
COPY ui/ ./
# vite menulis ke ../internal/web/dist (= /src/internal/web/dist)
RUN bun test && bun run build

FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/internal/web/dist ./internal/web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/sky-runner ./cmd/sky-runner \
 && CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w" \
      -o /out/sky-agent ./cmd/sky-agent \
 && CGO_ENABLED=0 GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags="-s -w" \
      -o /out/sky-agent-arm64 ./cmd/sky-agent

# Untuk pengembangan: ekspor binary agent tanpa menjalankan controller.
#   docker build --target agent-bin --output type=local,dest=./bin .
FROM scratch AS agent-bin
COPY --from=build /out/sky-agent /out/sky-agent-arm64 /

# Target default (stage terakhir): image controller.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sky-runner /sky-runner
# sky-agent ikut di image controller: host agent mengunduhnya dari controller
# (GET /agent/v1/artifacts/sky-agent). Versinya dari cmd/sky-agent/VERSION, bukan VERSION
# controller, supaya binary-nya sama persis bila kode agent tidak berubah.
COPY --from=build /out/sky-agent /out/sky-agent-arm64 /
# File label runner ditanam di image (tidak ada bind mount ke path host).
COPY --from=build /src/config/labels.yaml /etc/sky-runner/labels.yaml
# uid 65532 = "nonroot".
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/sky-runner"]
CMD ["serve"]

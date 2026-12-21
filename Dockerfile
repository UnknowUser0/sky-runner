# Image controller. Binary statis di atas scratch: tanpa shell, tanpa package manager.
FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/sky-runner ./cmd/sky-runner \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/sky-agent ./cmd/sky-agent

# Untuk pengembangan: ekspor binary agent tanpa menjalankan controller.
#   docker build --target agent-bin --output type=local,dest=./bin .
FROM scratch AS agent-bin
COPY --from=build /out/sky-agent /sky-agent

# Target default (stage terakhir): image controller.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sky-runner /sky-runner
# sky-agent ikut di image controller: host agent mengunduhnya dari controller
# (GET /agent/v1/artifacts/sky-agent), jadi versi agent selalu sama dengan controller.
COPY --from=build /out/sky-agent /sky-agent
# uid 65532 = "nonroot". File di secrets/ harus dimiliki uid ini (scripts/init-secrets.sh).
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/sky-runner"]
CMD ["serve"]

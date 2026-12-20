# Image controller. Binary statis di atas scratch: tanpa shell, tanpa package manager.
FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/sky-runner ./cmd/sky-runner

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sky-runner /sky-runner
# uid 65532 = "nonroot". File di secrets/ harus dimiliki uid ini (scripts/init-secrets.sh).
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/sky-runner"]
CMD ["serve"]

ARG GO_IMAGE=golang:1.27.3-trixie@sha256:f60ae44d428eea2e51bd3bf9b48295bc45989e43a418a59556a4693b023e677a
FROM ${GO_IMAGE} AS builder

WORKDIR /src
COPY go.mod go.sum ./
COPY *.go ./
COPY extensions/ ./extensions/
COPY vendor/ ./vendor/
RUN CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off go build -mod=vendor -trimpath -o /out/go .

FROM ${GO_IMAGE}
RUN mv /usr/local/go/bin/go /usr/local/go/bin/go-original
COPY --from=builder /out/go /usr/local/go/bin/go

FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN mkdir -p /src/public

ARG VERSION=dev
ARG GIT_COMMIT=unknown
ARG GIT_BRANCH=unknown
ARG BUILD_TIME=unknown

RUN CGO_ENABLED=0 go build -trimpath -tags timetzdata \
      -ldflags "-s -w \
        -X github.com/tuxbuddy/kubuddy-service/pkg/version.version=${VERSION} \
        -X github.com/tuxbuddy/kubuddy-service/pkg/version.commit=${GIT_COMMIT} \
        -X github.com/tuxbuddy/kubuddy-service/pkg/version.buildTime=${BUILD_TIME} \
        -X github.com/oekit/core/version.Version=${VERSION} \
        -X github.com/oekit/core/version.BuildCommit=${GIT_COMMIT} \
        -X github.com/oekit/core/version.BuildBranch=${GIT_BRANCH} \
        -X github.com/oekit/core/version.BuildTime=${BUILD_TIME}" \
      -o /out/kubuddy .

FROM alpine:3.25

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 kubuddy

ENV TZ=Asia/Shanghai

COPY --from=builder /out/kubuddy /usr/local/bin/kubuddy
RUN ln -s kubuddy /usr/local/bin/ku

COPY --from=builder /src/etc /app/etc
COPY --from=builder /src/public /app/public

USER kubuddy
WORKDIR /app

EXPOSE 8080 9090 19095

ENTRYPOINT ["/usr/local/bin/kubuddy"]
CMD ["-config", "/app/etc/config.yaml"]

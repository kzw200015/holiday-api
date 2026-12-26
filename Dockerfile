# 多阶段构建：Go 静态编译 → distroless 运行镜像。
# 编译阶段在构建机平台上交叉编译到目标平台，构建多平台镜像时无需 QEMU 模拟。

# Go 版本与 go.mod 对齐
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags='-s -w' -o /out/holiday-api ./cmd/server

# 只有静态二进制，带 CA 证书与时区数据，以 nonroot（65532）运行
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=builder /out/holiday-api /usr/local/bin/holiday-api
USER nonroot:nonroot
EXPOSE 8000
# 不传 -config：只用默认值和 HOLIDAY_ 前缀的环境变量
ENTRYPOINT ["/usr/local/bin/holiday-api"]

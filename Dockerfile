# vm-mcp-go 容器镜像
#
# 多阶段构建：编译静态二进制 -> 极简运行镜像。
# MCP Registry 的 OCI 归属验证依赖下面这个 LABEL，值必须与 server.json 的 name 完全一致。

# ---------- 构建阶段 ----------
FROM golang:1.23-alpine AS build
WORKDIR /src

# 先拷贝依赖清单，利用层缓存
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags "-s -w -X main.version=1.3.0" \
    -o /out/vm-mcp-go .

# ---------- 运行阶段 ----------
FROM alpine:3.20
RUN apk add --no-cache ca-certificates

COPY --from=build /out/vm-mcp-go /usr/local/bin/vm-mcp-go

LABEL io.modelcontextprotocol.server.name="io.github.zhiliaoya/vm-mcp-go"
LABEL org.opencontainers.image.title="vm-mcp-go"
LABEL org.opencontainers.image.description="Zero-dependency SSH/SFTP/port-forwarding MCP server for remote Linux"
LABEL org.opencontainers.image.source="https://github.com/zhiliaoya/vm-mcp-go"
LABEL org.opencontainers.image.licenses="MIT"

# MCP 走 stdio，容器也以 stdio 方式运行
ENTRYPOINT ["/usr/local/bin/vm-mcp-go"]

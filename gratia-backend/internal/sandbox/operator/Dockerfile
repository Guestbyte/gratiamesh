# MCP Go sandbox runner: precompiled binary + golang toolchain for per-command `go build`.
# Build: docker build -t gratiamesh-mcp-go:local -f Dockerfile .
# (context = this directory)
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY assets/main.go ./
RUN printf 'module gratiarunner\n\ngo 1.26\n' > go.mod \
	&& CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' -o /out/gratia-mcp-runner .

FROM golang:1.26-alpine
COPY --from=build /out/gratia-mcp-runner /usr/local/bin/gratia-mcp-runner
RUN addgroup -g 65532 -S nonroot && adduser -u 65532 -S -G nonroot nonroot \
	&& mkdir -p /tmp && chown -R nonroot:nonroot /tmp
ENV GOCACHE=/tmp/gocache \
	GOTOOLCHAIN=local \
	HOME=/tmp \
	TMPDIR=/tmp
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gratia-mcp-runner"]

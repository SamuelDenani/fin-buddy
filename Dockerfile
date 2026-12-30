FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /fin ./cmd/fin

FROM alpine:3.22
RUN adduser -D -u 10001 fin && mkdir /data && chown fin:fin /data
COPY --from=build /fin /usr/local/bin/fin
USER fin
ENV XDG_DATA_HOME=/data FIN_ADDR=0.0.0.0:8788 FIN_MCP_ADDR=0.0.0.0:8789
VOLUME /data
EXPOSE 8788 8789
CMD ["fin", "serve"]

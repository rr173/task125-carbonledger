# Build with the exact Go toolchain selected for this project.
FROM docker.m.daocloud.io/library/golang:1.26.3-bookworm AS build

WORKDIR /src

ENV GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=sum.golang.google.cn \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /out/carbonledger .

FROM docker.m.daocloud.io/library/alpine:3.20

COPY --from=build /out/carbonledger /carbonledger

ENTRYPOINT ["/carbonledger"]

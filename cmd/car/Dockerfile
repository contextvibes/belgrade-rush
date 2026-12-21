# The stock car the guide's deploy step uses: cmd/car alone, one static binary.
# Build it from the repo root; infra/publish-car.sh does, for linux/amd64:
#   docker build -f cmd/car/Dockerfile -t stock-car .
# Cross-compiled on the build machine's own platform, as the referee's image is.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod ./
COPY cmd/car ./cmd/car
COPY internal/brain ./internal/brain
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags='-s -w' -o /car ./cmd/car

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /car /car
ENTRYPOINT ["/car"]

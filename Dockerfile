# The referee and the hosted-taxi service (cmd/hosted), each one static
# binary in one image; web/ is embedded, so nothing else is copied. The image starts
# the referee; the hosted-taxi service is the same image deployed with --command=/hosted.
# Built on the build machine's own platform and cross-compiled to the target's,
# so an arm64 Mac builds the linux/amd64 image Cloud Run runs without emulation:
#   docker build --platform linux/amd64 -t referee .
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags='-s -w' -o /referee ./cmd/referee && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags='-s -w' -o /hosted ./cmd/hosted

# distroless/static: CA certificates for the Routes and Firestore calls, no shell,
# runs as nonroot. Keys arrive as env (Secret Manager on Cloud Run), never in a layer.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /referee /referee
COPY --from=build /hosted /hosted
# /tmp is the one writable place: the routes cache and the file snapshot go there.
# On Cloud Run the snapshot is Firestore (FIRESTORE_PROJECT), and /tmp is lost on a restart.
# Arguments given at run time (Cloud Run --args) are appended to these.
ENTRYPOINT ["/referee", "-cache", "/tmp/routes.json", "-snapshot", "/tmp/state.json"]

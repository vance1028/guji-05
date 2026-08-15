# guji ships as a single static binary, so the image is a two stage build:
# the official Go image compiles it and a scratch image carries it.
#
#   docker build -t guji .
#   docker run --rm -p 8760:8760 guji
#   docker run --rm guji overview
#
# The service keeps everything in memory and preloads a demo data set, so the
# container needs no volume, no database and no network access of its own.

FROM golang:1.22 AS build

WORKDIR /src

ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOOS=linux

# The module has no third party dependencies, so this layer only has to see
# go.mod to be cached.
COPY go.mod ./
RUN go mod download

COPY . .

RUN go build -trimpath -ldflags="-s -w" -o /out/guji ./cmd/guji

# Run the checks in the same image the binary was built with.
FROM build AS verify
RUN go vet ./... && go test ./... -count=1

FROM scratch AS runtime

COPY --from=build /out/guji /guji

# The HTTP API listens here; override it with -addr.
EXPOSE 8760

USER 65532:65532

ENTRYPOINT ["/guji"]
CMD ["serve", "-addr", "0.0.0.0:8760"]

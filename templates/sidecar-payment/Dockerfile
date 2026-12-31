FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY main.go .
RUN GO111MODULE=off CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /sidecar main.go

FROM gcr.io/distroless/static-debian12
COPY --from=build /sidecar /sidecar
EXPOSE 8080
ENTRYPOINT ["/sidecar"]

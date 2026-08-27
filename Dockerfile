FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/time-control-plane ./cmd/time-control-plane
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/time-control-plane /time-control-plane
USER nonroot:nonroot
EXPOSE 8096 319/udp 320/udp 123/udp
ENTRYPOINT ["/time-control-plane"]

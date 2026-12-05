FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/torzen-api ./cmd/torzen-api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/torzen-api /torzen-api
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=4s --retries=3 CMD ["/torzen-api", "-healthcheck"]
ENTRYPOINT ["/torzen-api"]

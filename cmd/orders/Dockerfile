FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/shared ./internal/shared
COPY internal/orders ./internal/orders
COPY cmd/orders ./cmd/orders
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service ./cmd/orders

FROM alpine:3.22
COPY --from=build /service /service
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/service"]

FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/shared ./internal/shared
COPY internal/payments ./internal/payments
COPY cmd/payments ./cmd/payments
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service ./cmd/payments

FROM alpine:3.22
COPY --from=build /service /service
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/service"]

FROM golang:1.26.4 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

# The server opens the country database from its working directory.
WORKDIR /

COPY --from=builder /server /server
COPY --from=builder /app/dbip-country-lite.mmdb /dbip-country-lite.mmdb

EXPOSE 8080

ENTRYPOINT ["/server"]
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/gophermart ./cmd/gophermart

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/gophermart /gophermart
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/gophermart"]

# Build stage
FROM golang:1.27-alpine AS builder

WORKDIR /build

RUN apk --no-cache add git

# Copy engine module
COPY engine/go.mod engine/go.sum ./engine/
COPY engine/pkg ./engine/pkg

# Copy SDK module
COPY sdk/go/go.mod sdk/go/go.sum ./sdk/go/
COPY sdk/go ./sdk/go

# Copy example
COPY examples/order-creator/go.mod examples/order-creator/go.sum* ./examples/order-creator/
COPY examples/order-creator/main.go examples/order-creator/*.schema.json ./examples/order-creator/

# Download dependencies
WORKDIR /build/examples/order-creator
RUN go mod edit -replace github.com/argyll-systems/argyll/engine=../../engine
RUN go mod edit -replace github.com/argyll-systems/argyll/sdk/go=../../sdk/go
ENV GOFLAGS=-mod=mod
RUN go mod download

# Build the executable
RUN CGO_ENABLED=0 GOOS=linux go build -o order-creator main.go

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates curl

WORKDIR /app

# Copy the binary
COPY --from=builder /build/examples/order-creator/order-creator .

# Set default environment variables
ENV STEP_PORT=8084
ENV STEP_HOSTNAME=order-creator
ENV ARGYLL_URL=http://gateway:8080

EXPOSE 8084

CMD ["./order-creator"]

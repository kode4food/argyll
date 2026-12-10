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
COPY examples/user-resolver/go.mod examples/user-resolver/go.sum* ./examples/user-resolver/
COPY examples/user-resolver/main.go examples/user-resolver/*.schema.json ./examples/user-resolver/

# Download dependencies
WORKDIR /build/examples/user-resolver
RUN go mod edit -replace github.com/argyll-systems/argyll/engine=../../engine
RUN go mod edit -replace github.com/argyll-systems/argyll/sdk/go=../../sdk/go
ENV GOFLAGS=-mod=mod
RUN go mod download

# Build the executable
RUN CGO_ENABLED=0 GOOS=linux go build -o user-resolver main.go

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates curl

WORKDIR /app

# Copy the binary
COPY --from=builder /build/examples/user-resolver/user-resolver .

# Set default environment variables
ENV STEP_PORT=8082
ENV STEP_HOSTNAME=user-resolver
ENV ARGYLL_URL=http://gateway:8080

EXPOSE 8082

CMD ["./user-resolver"]

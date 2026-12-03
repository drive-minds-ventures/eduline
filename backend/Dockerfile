FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /eduline ./cmd/eduline

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /eduline /eduline
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/eduline"]
CMD ["serve"]

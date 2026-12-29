FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /devserver ./cmd/devserver

FROM alpine:3
RUN adduser -D -H app
COPY --from=build /devserver /devserver
USER app
EXPOSE 8083
ENTRYPOINT ["/devserver"]

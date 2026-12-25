FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY data ./data
RUN CGO_ENABLED=0 GOTOOLCHAIN=local go build -trimpath -o /console .

FROM alpine:3.22
RUN adduser -D -H -u 10001 console && mkdir /data && chown console:console /data && chmod 700 /data
COPY --from=build /console /app/console
USER console
EXPOSE 8080
ENTRYPOINT ["/app/console"]

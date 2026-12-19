FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN cp DESIGN.md site/design.md && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /ondorio . && mkdir /data

FROM scratch
COPY --from=build /ondorio /ondorio
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=10001:10001 /data /data
ENV ONDORIO_DB=/data/ondorio.db
VOLUME /data
EXPOSE 8080
USER 10001:10001
ENTRYPOINT ["/ondorio"]

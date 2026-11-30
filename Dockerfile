# Compilation sur la plateforme de la machine de build, cross-compilée vers la cible :
# pas d'émulation, donc rapide même pour une image multi-architecture.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /mailcreel ./cmd/mailcreel
# Dossier de données inscriptible pour l'utilisateur non-root (image scratch : pas de shell au runtime).
RUN mkdir /data && chown 65534:65534 /data

FROM scratch
LABEL org.opencontainers.image.title="MailCreel" \
      org.opencontainers.image.description="Serveur SMTP de test avec interface web : capture les mails sans jamais les envoyer." \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /mailcreel /mailcreel
COPY --from=build --chown=65534:65534 /data /data
USER 65534:65534
VOLUME /data
EXPOSE 1025 8025
ENTRYPOINT ["/mailcreel"]

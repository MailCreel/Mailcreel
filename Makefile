VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: help build run test vet fmt docker smoke clean

help: ## Liste les commandes
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-8s %s\n", $$1, $$2}'

build: ## Compile le binaire ./mailcreel
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o mailcreel ./cmd/mailcreel

run: ## Lance en local (SMTP :1025, UI :8025)
	go run ./cmd/mailcreel

test: ## Tests unitaires (avec détecteur de data races)
	go test -race -count=1 ./...

vet: ## go vet
	go vet ./...

fmt: ## Formate le code
	gofmt -w .

docker: ## Construit l'image Docker mailcreel
	docker build --build-arg VERSION=$(VERSION) -t mailcreel .

smoke: docker ## Test de fumée sur l'image
	scripts/smoke.sh mailcreel

clean: ## Supprime le binaire compilé
	rm -f mailcreel

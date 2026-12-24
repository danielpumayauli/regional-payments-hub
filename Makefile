.PHONY: up down logs build test vet iac-check iac-preview

up:
	docker compose up --build -d

down:
	docker compose down -v

logs:
	docker compose logs -f api

build:
	docker run --rm -v "$(CURDIR):/src" -w /src golang:1.22-alpine go build ./...

vet:
	docker run --rm -v "$(CURDIR):/src" -w /src golang:1.22-alpine go vet ./...

test:
	docker run --rm -v "$(CURDIR):/src" -w /src golang:1.22-alpine go test -v -cover ./...

iac-check:
	docker run --rm -v "$(CURDIR):/src" -w /src/iac golang:1.22-alpine sh -c "go vet ./... && go build -o /tmp/iac-bin ./..."

iac-preview:
	cd iac && pulumi preview --diff

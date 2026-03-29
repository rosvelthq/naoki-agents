.PHONY: build run test lint clean

BINARY := naoki
NAOKI_DIR := src/presentation/naoki

build:
	cd $(NAOKI_DIR) && go build -o ../../../$(BINARY) .

run: build
	./$(BINARY)

test:
	@for dir in $$(find src -name go.mod -exec dirname {} \;); do \
		echo "testing $$dir..."; \
		(cd $$dir && go test ./...) || exit 1; \
	done

lint:
	@for dir in $$(find src -name go.mod -exec dirname {} \;); do \
		echo "vetting $$dir..."; \
		(cd $$dir && go vet ./...) || exit 1; \
	done

clean:
	rm -f $(BINARY)

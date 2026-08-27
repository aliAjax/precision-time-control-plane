.PHONY: fmt test race vet build run smoke clean
fmt:
	gofmt -w $$(find . -name '*.go')
test:
	go test ./...
race:
	go test -race ./...
vet:
	go vet ./...
build:
	mkdir -p build && go build -trimpath -o build/time-control-plane ./cmd/time-control-plane
run:
	go run ./cmd/time-control-plane
smoke:
	./scripts/smoke.sh
clean:
	rm -f build/time-control-plane

BUILD_GO = ../../private/devops/build_tasks/build_go.sh
ifeq ($(OS),Windows_NT)
	BINARY = qq.exe
else
	BINARY = qq
endif
DESTDIR = ~/.local/bin

all: build

build:
	BIN_DIR=./bin bash $(BUILD_GO) --compile-only

test: build
	bash ./tests/test.sh
	bash $(BUILD_GO) --testsuite
	go test -race ./...

lint:
	bash $(BUILD_GO) --lint-only

clean:
	BIN_DIR=./bin bash $(BUILD_GO) --clean
	rm -f qq_test_binary coverage.out coverage.html
	go clean -testcache

install: build test
	mkdir -p $(DESTDIR)
	cp bin/$(BINARY) $(DESTDIR)

demo: build
	vhs docs/qq.tape

docker-push:
	docker buildx build --platform linux/amd64,linux/arm64 . -t jfryy/qq:latest --push

.PHONY: all build test lint clean install demo docker-push

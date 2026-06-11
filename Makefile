.PHONY: all libs build test test-unit test-pow test-integration bench clean

export CGO_ENABLED=1
export PATH := $(HOME)/sdk/go/bin:$(PATH)

PQDILITHIUM := ../pq-dilithium-c
PQPOW := ../pq-pow-dilithium

all: libs build test

build: libs
	go build -o bin/validator ./cmd/validator

libs:
	$(MAKE) -C $(PQDILITHIUM)
	$(MAKE) -C $(PQPOW)

test: libs test-unit test-integration

test-unit: libs
	go test -v ./consensus/ ./powbridge/ ./keys/ -count=1

test-pow:
	go test -v ./powbridge/... ./consensus/ -run 'Pow|Prove|Verify' -count=1

test-integration: libs
	go test -v ./tests/ -count=1 -timeout 180s

clean:
	$(MAKE) -C $(PQPOW) clean
	$(MAKE) -C $(PQDILITHIUM) clean
	rm -f bin/validator
	go clean -testcache

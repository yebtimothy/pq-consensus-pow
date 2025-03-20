.PHONY: all libs test test-pow bench clean

export CGO_ENABLED=1
export PATH := $(HOME)/sdk/go/bin:$(PATH)

PQDILITHIUM := ../pq-dilithium-c
PQPOW := ../pq-pow-dilithium

all: libs test

libs:
	$(MAKE) -C $(PQDILITHIUM)
	$(MAKE) -C $(PQPOW)

test: libs
	go test -v ./...

test-pow:
	go test -v ./powbridge/... ./consensus/ -run 'Pow|Prove|Verify' -count=1

clean:
	$(MAKE) -C $(PQPOW) clean
	$(MAKE) -C $(PQDILITHIUM) clean
	go clean -testcache

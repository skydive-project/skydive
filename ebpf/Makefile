LLC ?= llc
CLANG ?= clang
DOCKER_FILE ?= Dockerfile
DOCKER_EBPF_BUILDER_IMAGE ?= skydive/ebpf-builder
# The published builder is amd64-only. Build natively elsewhere. Override
# with EBPF_BUILDER_MODE=pull for a custom multi-architecture image.
EBPF_BUILDER_MODE ?= $(if $(filter x86_64 amd64,$(shell uname -m)),pull,build)
UID ?= $(shell id -u)
GID ?= $(shell id -g)

.PHONY: clean build-ebpf-docker-image pull-ebpf-docker-image docker-ebpf-build

ebpf-build: flow-gre.o flow.o

all: clean docker-ebpf-build

%.o: %.c
	$(CLANG) \
		-I$${GOPATH}/pkg/mod/github.com/iovisor/gobpf@v0.0.0-20200329161226-8b2cce9dac28/elf/include \
		-D__KERNEL__ -D__ASM_SYSREG_H -D__TARGET_ARCH_BPF -Wno-unused-value -Wno-pointer-sign \
		-Wno-compare-distinct-pointer-types \
		-Wno-gnu-variable-sized-type-not-at-end \
		-Wno-address-of-packed-member -Wno-tautological-compare \
		-Wno-compare-distinct-pointer-types -Wno-unknown-warning-option \
		-fno-stack-protector \
		-fno-jump-tables \
		-fno-common \
		-O2 -g -emit-llvm -c $< -o ebpf.bc
	$(LLC) -march=bpf -filetype=obj -mattr=dwarfris -o $@ ebpf.bc
	rm -f ebpf.bc

clean:
	rm -f ebpf/*.o

build-ebpf-docker-image:
	docker build -t $(DOCKER_EBPF_BUILDER_IMAGE) -f $(DOCKER_FILE) .

pull-ebpf-docker-image:
	docker pull $(DOCKER_EBPF_BUILDER_IMAGE)

docker-ebpf-build: $(EBPF_BUILDER_MODE)-ebpf-docker-image
	docker run --rm \
		--env=UID=$(UID) \
		--env=GID=$(GID) \
		--env=GOPATH=/go \
		-v $(GOPATH):/go \
		-v $(GOPATH)/pkg:/go/pkg \
		--workdir=/go/src/github.com/skydive-project/skydive/ebpf \
		$(DOCKER_EBPF_BUILDER_IMAGE) \
		sh -c "make ebpf-build && chown -R $(UID):$(GID) ."

ebpf-test:
	cd tests; go build -tags="ebpf" && sudo ./tests

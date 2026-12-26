.PHONY: gen-api gen-rpc gen-model build test vet run-user run-agent run-gateway

gen-api:
	goctl api go -api gateway/gateway.api -dir gateway --style gozero --type-group

gen-rpc:
	goctl rpc protoc user/user.proto --go_out=./user --go-grpc_out=./user --zrpc_out=./user --style gozero
	goctl rpc protoc agent/agent.proto --go_out=./agent --go-grpc_out=./agent --zrpc_out=./agent --style gozero

# Generate GORM models/queries from the live PostgreSQL databases (tables must exist: see sql/*.sql)
gen-model:
	go run ./user/internal/gen
	go run ./agent/internal/gen

build:
	go build -o bin/user ./user
	go build -o bin/agent ./agent
	go build -o bin/gateway ./gateway

test:
	go test -v ./common/... ./user/... ./gateway/... ./agent/...

vet:
	go vet ./...

run-user:
	./bin/user -f user/etc/user.yaml
run-agent:
	./bin/agent -f agent/etc/agent.yaml
run-gateway:
	./bin/gateway -f gateway/etc/gateway.yaml

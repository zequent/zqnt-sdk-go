module github.com/zequent/zqnt-sdk-go/v3/edge/runtime/identity/tpmsim

go 1.26.2

require (
	github.com/google/go-tpm v0.9.8
	github.com/zequent/zqnt-api/go/v3 v3.0.1-0.20261103134345-01ced2ea30aa
	github.com/zequent/zqnt-sdk-go/v3 v3.0.0
)

require (
	github.com/google/go-tpm-tools v0.4.11
	github.com/google/uuid v1.6.0 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260817212433-ac3dfec99bb1 // indirect
	google.golang.org/grpc v1.85.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/zequent/zqnt-sdk-go/v3 => ../../../..

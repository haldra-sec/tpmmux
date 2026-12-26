module github.com/haldra-sec/tpmmux/integration

go 1.27.5

require (
	github.com/canonical/go-tpm2 v1.17.0
	github.com/google/go-tpm v0.9.8
	github.com/google/go-tpm-tools v0.4.11
	github.com/haldra-sec/tpmmux v0.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/canonical/go-kbkdf v0.0.0-20250104172618-3b1308f9acf9 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/sys v0.45.0 // indirect
)

replace github.com/haldra-sec/tpmmux => ..

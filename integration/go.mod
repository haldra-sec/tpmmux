module github.com/haldra-sec/tpmmux/integration

go 1.24.0

require (
	github.com/canonical/go-tpm2 v1.17.0
	github.com/google/go-tpm v0.9.8
	github.com/google/go-tpm-tools v0.4.9
	github.com/haldra-sec/tpmmux v0.0.0
	github.com/stretchr/testify v1.11.1
)

require (
	github.com/canonical/go-kbkdf v0.0.0-20250104172618-3b1308f9acf9 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	golang.org/x/sys v0.38.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/haldra-sec/tpmmux => ..

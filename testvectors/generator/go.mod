module github.com/cinode/go-core/testvectors/generator

go 1.27

require (
	github.com/cinode/go-core v0.0.0-00010101000000-000000000000
	golang.org/x/crypto v0.59.0
)

require golang.org/x/sys v0.50.0 // indirect

// The generator is always used together with the go-core version it lives in
replace github.com/cinode/go-core => ../..

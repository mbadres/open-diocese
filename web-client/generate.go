// Package webclient holds the module-wide code generation directives.
// Run `go generate ./...` before building; generated files are not committed.
package webclient

// Order matters: Tailwind runs last so it sees every class used in templates and scripts.
//go:generate go tool templ generate
//go:generate go tool shadcn-templ bundle
//go:generate tailwindcss -i ./assets/css/globals.css -o ./assets/css/output.css --minify

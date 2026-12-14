# Included source

The semver directory contains the unmodified semver.go, LICENSE and PATENTS from golang.org/x/mod v0.25.0, as bundled with Go 1.25.6 under src/cmd/vendor/golang.org/x/mod. Its [upstream source](https://go.googlesource.com/mod/+/refs/tags/v0.25.0/semver/semver.go) implements Semantic Versioning comparison. The SHA-256 of semver.go is 23305fff81d9a4a2bcf643f65087287349dfd03c97aea8b7f947b1da1cd1b6a2. Tygo adds package validation and requirement evaluation in internal/project.

The runtime links the installed Go runtime and system libffi. The repository does not redistribute their binaries.

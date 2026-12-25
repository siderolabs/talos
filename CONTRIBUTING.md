# Contributing

More information about contributing to Talos can be found in the [Documentation](https://docs.siderolabs.com/talos/latest/build-and-extend-talos/custom-images-and-development/developing-talos).

Before you start working on a feature, please read [how we decide what goes into Talos Linux](GOVERNANCE.md).

## Developer Certificate of Origin

All commits require a [DCO](https://developercertificate.org/) sign-off.
This is done by committing with the `--signoff` flag.

## Development

The build process for this project is designed to run entirely in containers.
To get started, run `make help` and follow the instructions.

## Conformance

To verify conformance status, run `make conformance`.
This runs a series of tests on the working tree and is required to pass before a contribution is accepted.

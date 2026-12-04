# Security Policy

## Reporting a vulnerability

If the repository offers private vulnerability reporting, submit your report through that channel. Otherwise, contact a maintainer privately using a project contact they have published. If neither option is available, open an issue asking for a private security contact. Keep vulnerability details and affected files out of the public issue.

In the private report, include the affected vaire version (from `./vaire -version`) or commit, the affected stage, and the impact you observed. A minimal C file, the flags you used, and your Clang and readelf versions can help a maintainer investigate. Remove credentials, private paths, and proprietary source before sharing logs or sample files. Coordinate public disclosure with the maintainer handling the report.

## Inspecting C files

vaire invokes the selected compiler and readelf directly. It builds and inspects the resulting executable without launching it. Compiler and linker flags are passed through to local tools, which run with your account’s filesystem permissions. Use trusted tool binaries and flags. Inspect unfamiliar inputs in an isolated environment with access only to the files needed for the build.

Each tool invocation has a 60-second timeout. vaire retains up to 64 MiB each of standard output and standard error per invocation. By default it removes its private temporary build directory on exit. With `-keep` or an explicit `-workdir`, the artifacts remain on disk. Choose a dedicated directory when using `-workdir`, since output names are derived from the source filename.

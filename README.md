# chronicle-queue-go

A Go port of [Chronicle Queue](https://github.com/OpenHFT/Chronicle-Queue): a persisted,
low-latency, broker-less message queue backed by memory-mapped files, with one writer
lock and many lock-free readers.

Status: in development. The on-disk format is Go-native and is not compatible with
Java `.cq4` files. Supported platforms: macOS and Linux.

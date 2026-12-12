# Testing

## Tiers

| Tier | Command | Prerequisites |
|---|---|---|
| Unit, loopback and chaos | `make test` | None. PTY tests skip if a PTY cannot be created |
| PTY required | `make test-pty` | A PTY: its absence fails the run. CI runs this on Linux and macOS |
| Chaos, long | `make chaos` (`CHAOS_ITERATIONS`, default 10) | A PTY. Nightly |
| Race detector | `make test-race` | As above |
| Coverage | `make coverage`, `make coverage-check` | As above |
| Per-package floor | `make coverage-pkg-check` | As above. `COVER_PKG_MIN` 90; lowest measured on Linux at v0.4.1: 94.6 %, the root package |
| Fuzz | `make fuzz` (`FUZZTIME=1m make fuzz`) | None |
| Benchmarks | `make bench` | The repository has no `Benchmark` functions yet, so this runs nothing |
| Cross-compilation | `make cross` | None. Builds and vets every target of the CI matrix; `go vet` compiles the test files too. Runs no test |
| 32-bit | `GOARCH=386 go test -count=1 ./...` | A linux/amd64 host, which executes 386 binaries. No race detector. Nightly |
| Local gate | `make check` | `staticcheck`, `golangci-lint`, `govulncheck` on `PATH` |

There is no `e2e` target: the library has no separate end-to-end suite and no peer of its own. The PTY tests in the root package exercise `Open`, `Read`, `Write` and `Close` against a real kernel tty layer. There is no interop suite and no hardware test.

## Environment variables

| Variable | Effect |
|---|---|
| `SERIAL_REQUIRE_PTY` | `1` fails PTY tests instead of skipping them |
| `SERIAL_CHAOS_SEED` | Fixes the seed of the chaos tests. Each run logs the seed it used |
| `SERIAL_CHAOS_ITERATIONS` | Multiplies the chaos rounds |
| `SERIAL_LOOPBACK_PTY1`, `SERIAL_LOOPBACK_PTY2` | Device paths of an external pair (for example from `socat`) for `TestReadWrite`, instead of the PTY it creates |

`-short` reduces the chaos rounds.

```bash
SERIAL_CHAOS_SEED=<seed> go test -run TestChaos -v .
SERIAL_CHAOS_ITERATIONS=10 go test -race -run TestChaos .
```

`SERIAL_REQUIRE_PTY=1` turns a missing PTY, or an unusable external loopback pair, into a failure instead of a skip (`make test-pty`, `make chaos`). The remaining skips are not prerequisites of a CI job: `/dev/null` missing, `RLIMIT_NOFILE` too low for the descriptor test, or a kernel that accepts the RS485 ioctl on a PTY.

.github/workflows/nightly.yml runs the chaos tests with more rounds on Linux and macOS, every fuzz target for five minutes (failing inputs are uploaded as an artifact), and all tests as a linux/386 binary with `SERIAL_REQUIRE_PTY=1`.

## What runs where

| Tests | Build constraint | Fault or behaviour |
|---|---|---|
| `TestReadWrite`, `TestReadAfterHangup` | darwin, linux, freebsd, openbsd, netbsd | PTY loopback. `openbsd` and `netbsd` have no programmatic PTY helper, so these skip there; only `TestReadWrite` can use the environment variables above instead |
| `close_posix_test.go` | same | `Close` during `Read` and `Write`, after them, twice and from several goroutines: the [lifecycle contract tests](#lifecycle-contract-tests) |
| `TestChaos*` in `chaos_test.go` | same | Line fragmentation, hangups, random configs (with every flow control), open and close churn, termios restore (with RTS/CTS and XON/XOFF), write backpressure |
| `TestChaosModemLinesDuringClose` | same | `SetDTR`, `SetRTS`, `ModemStatus` and `LineErrors` from four goroutines during a `Read` and a `Write`, with `Close` at a random moment: `ErrLineInUse` only for RTS under RTS/CTS, `ErrClosed` for every call that starts after `Close` returned, no descriptor leak |
| `TestChaos*` in `chaos_linux_test.go` | linux | Signal storms during blocking reads, descriptors above `FD_SETSIZE` |
| `wait_select_test.go` | darwin, openbsd | Descriptors that do not fit an `FdSet` are refused; the bit arithmetic of the set |
| `wait_poll_bsd_test.go` | freebsd, netbsd | The conversion of a time-out to `poll`'s argument. No job runs it |
| `verify_posix_test.go` | darwin, linux, freebsd, openbsd, netbsd | `Config.VerifySettings`: the comparison of termios as set and as read back, the RS-485 read-back against a replaced ioctl that changes or drops a delay, and `Open` over a PTY, where a Linux PTY does not take a parity or other data bits |
| `modem_posix_test.go` | darwin, linux, freebsd, openbsd, netbsd | Flow control: the termios bits of each mode and their read-back, `Open` with `VerifySettings` over a PTY, and XON/XOFF holding output over a PTY (skipped where the master takes no read deadline). Modem lines: `SetDTR`, `SetRTS` and `ModemStatus` against a replaced ioctl, `ErrLineInUse`, `ErrClosed`, and `ENOTTY` from a Linux PTY |
| `flow_dsr_posix_test.go` | darwin, linux, freebsd, openbsd, netbsd | DTR/DSR flow control in user space against replaced modem, output and input-queue ioctls: the output held and resumed with DSR, DTR and its hysteresis, each ioctl's failure, the sampling goroutine and `halt`, and `Open` over a PTY with the replaced ioctls; without them `Open` fails with `ENOTTY` |
| `flow_dsr_linux_test.go` | linux | Over a PTY, a suspended output (`TCXONC`) holds a `Write` until it resumes, and `TIOCINQ` counts unread bytes |
| `TestCloseStopsDSRFlow`, `TestChaosDSRFlowDuringClose` | darwin, linux, freebsd, openbsd, netbsd | `Close` stops the sampling goroutine and resumes the output after 50 opens, and with DSR and the input queue changing at random during a `Read`, a `Write` and the modem-line methods; `ErrClosed` after `Close`; `leakCheck` fails the test if a goroutine outlives its port, no descriptor leaks |
| `lineerrors_linux_test.go` | linux | `LineErrors` against a replaced `TIOCGICOUNT`: the counters taken from `Open`, the error wrap, `ErrClosed`; `ENOTTY` from a PTY, where `Open` still works |
| `lineerrors_test.go`, `errno_test.go` | none | `LineErrors.Sub` and `Any`, the counting of the `ClearCommError` flags, and `errnoErr` |
| `flow_test.go` | none | `FlowControl` parsing, text and validation, the lines flow control or RS-485 drive, and the Windows DCB flags, `EscapeCommFunction` functions and `GetCommModemStatus` bits against the Win32 header values |
| `serial_windows_test.go` | windows | Baud rate check, the conversion of a time-out to `COMMTIMEOUTS`, the size of the DCB, the DCB of each flow control, the modem-line methods and `LineErrors` of a closed port, and `Write` on a replaced `WriteFile`: a short count, a count out of range, a buffer written in several calls, an error. `Close` during a `Read` or `Write` on a replaced `ReadFile`, `WriteFile` and `CancelIoEx`, and I/O after `Close`. The address check of `Open` against a replaced `CreateFile`. No test opens a port |
| `io_gate_test.go` | none | The count of active calls and the cancel loop of the Windows `Close`, on every platform, with `testing/synctest` |
| `device_name_test.go` | none | The Windows address check, on every platform: the device names it takes and the forms it refuses; `FuzzWindowsDeviceName` |
| `TestWriteChunks` | none | The loop of the Windows `Write`, on every platform: the split at the per-call limit, a short count with and without a time-out, an error on any call |
| `TestOpenBSDSystemCallsByNumber` | none | Reads the source files built for OpenBSD: they make no system call by number other than ioctl, which is all `syscall.Syscall` carries out there. No test runs on OpenBSD |

Where the tests run:

| System | Job | What runs |
|---|---|---|
| Linux (`ubuntu-latest`) | `ci` of [ci.yml](.github/workflows/ci.yml), which is the shared workflow, on Go 1.26 and 1.27; `pty`; `coverage-floor` | All tests: with and without the race detector in `ci`, with it and `SERIAL_REQUIRE_PTY=1` in `pty`, with coverage in `coverage-floor` |
| macOS (`macos-latest`) | `pty` | All tests with the race detector and `SERIAL_REQUIRE_PTY=1` |
| Windows (`windows-latest`) | `windows` | `go test -count=1 ./...`: the tests without a build constraint and `serial_windows_test.go` |
| linux/386 | `test-386` of [nightly.yml](.github/workflows/nightly.yml) | All tests, without the race detector |
| FreeBSD, NetBSD, OpenBSD | none | Nothing. `cross-build` builds and vets them |

The `cross-build` job builds and vets (`go vet ./...`, which compiles the tests) for linux on amd64, arm and arm64, macOS on amd64 and arm64, Windows on amd64 and arm64, FreeBSD on amd64 and arm64, NetBSD on amd64 and OpenBSD on amd64. Run `make test` on a system no job covers to exercise its backend.

## Lifecycle contract tests

The rows are those of the contract test matrix in otfabric/engineering `standards/lifecycle.md`. The library has one long-lived type, `Port`. The POSIX tests below run on Linux and macOS over a PTY. The Windows tests run on `windows-latest` against replaced `ReadFile`, `WriteFile`, `CancelIoEx` and `CreateFile`; no test opens a port there.

| Row | Scenario | Applies | Tests and what they assert |
|---|---|---|---|
| L1 | Close twice | MUST | `TestCloseIdempotent`, `TestIOAfterCloseReturnsErrClosed`: the second `Close` returns nil. Windows: `TestCloseCancelsIO` |
| L2 | Two goroutines call Close | MUST | `TestConcurrentClose`: four goroutines, all return nil. `TestCloseUnblocksRead`, `TestCloseUnblocksWrite`: a second `Close` while the first waits for I/O returns nil and leaves the descriptor open. Windows: `TestIOGateShutCancelsAndWaits`, on the gate of the port: a second shut while the first waits returns at once |
| L3 | Close during a blocked read | MUST | `TestCloseUnblocksRead`: the `Read` returns `ErrClosed`; until it has unregistered, `Close` has not returned and the descriptor is open; afterwards `Close` returns nil and the port holds no descriptor. Windows: `TestCloseCancelsIO/Read`, `TestCloseCancelsAgain`: `Close` cancels the `ReadFile`, again every 10 ms while it has not returned, and returns after the `Read`, which returns `ErrClosed` |
| L4 | Close during a write | MUST | `TestCloseUnblocksWrite`: the same for a `Write` that waits for room, which returns a partial count with `ErrClosed`. Windows: `TestCloseCancelsIO/Write`, and `TestCloseBetweenWritePieces` for a `Close` between two `WriteFile` calls |
| L5 | Close during handshake | n/a | No handshake |
| L6 | Cancel a pending request | n/a | No request and response, and no context API |
| L7 | Response after a time-out | n/a | No correlation of requests and responses |
| L8 | Response after reconnect | n/a | No reconnect |
| L9, L10, L11 | Callbacks | n/a | No callbacks |
| L12 | Queue at capacity | n/a | No queue. The wake pipe takes one byte, written once by `Close` |
| L13 | Concurrent sessions | n/a | No sessions. One reader and one writer on a port: `TestChaosFullDuplexFragmentingRelay` |
| L14 | Failure during construction | MUST | `TestOpenNonexistentDevice`, `TestOpenNotACharacterDevice`, `TestOpenNotATerminal`, `TestOpenRS485Unsupported`, `TestOpenVerifySettingsResetsPort`, `TestCloseStopsDSRFlow` (DTR/DSR on a port whose DSR cannot be read): the port is reset and the descriptor closed, and no sampling goroutine is left. Windows: `TestOpenAddress`, an address that is not a device name fails before `CreateFile`. `TestChaosOpenCloseChurn`, `TestCloseDoesNotLeakDescriptors`: the count of open descriptors. Not tested: a failure to create the wake pipe |
| L15 | `Shutdown(ctx)` | n/a | No graceful shutdown |
| L16 | Close racing reconnect | n/a | No reconnect |

I/O after `Close`: `TestIOAfterCloseReturnsErrClosed`; Windows: `TestCloseCancelsIO`. The `ModemLines` methods after `Close`, also on a line that flow control drives: `TestModemLinesInUseAndClosed`, `TestChaosModemLinesDuringClose`; Windows: `TestModemLinesClosedWindows`.

Rows that apply and have no test: L2 on a Windows port (it is tested on its gate), L14 on Windows for a failure after `CreateFile`, where no test opens a port, and L14 for a failure to create the wake pipe.

`TestCloseUnblocksRead` and `TestCloseUnblocksWrite` do not sleep. The POSIX `port` calls an unexported hook, nil outside tests, before each wait for the descriptor and before a call unregisters. The test starts `Close` when the call has reached its wait, holds the call in the hook once `Close` has woken it, and then takes the port's mutex: `Close` gives the mutex up only while it waits for the call, or when it returns, so the state the test reads is one of those two. With the wait removed from `Close` both tests fail.

## Callback isolation matrix

The callback regression rows C1 to C12 (otfabric/engineering `standards/concurrency.md`, policy 1.8, CONC-R01 and CONC-R02) cover application code that the library calls. go-serial has no such call site: `Config` has no function or interface field (`config.go`), the `Port` that `Open` returns is the caller's, not injected, and `ModemLines` is implemented by the library. The only function values are platform hooks set in `init` (`serial.go`, `serial_posix.go`, `serial_windows.go`), system-call seams that tests replace (`modemIoctl`, `icountIoctl`, `rs485Ioctl`, `createFile`) and the port's test hook, nil outside tests. There is no logger, metrics or observer. The one goroutine the library starts, the DTR/DSR sampler of a POSIX port (`flow_dsr_posix.go`), runs only library code and is stopped by `Close` (`TestCloseStopsDSRFlow`, `TestChaosDSRFlowDuringClose`). The only caller-supplied input is the `[]byte` of `Read` and `Write`. No row has a mechanism to test.

| Row | Reason it does not apply |
|---|---|
| C1 A callback blocks indefinitely | n/a: no callback. A `Read` or `Write` that waits for the device blocks only the caller's call, and `Close` wakes it (L3, L4) |
| C2 A callback re-enters the API that called it | n/a: no callback runs inside a `Port` method |
| C3 A callback calls another API of the library | n/a: no callback; the port mutex is held only to register a call and in `Close`, never across code the library does not own |
| C4 A callback calls `Close` | n/a: no callback. `Close` from another goroutine during I/O is L2 to L4 |
| C5 Every execution reservation is occupied | n/a: no execution reservation, budget or pool |
| C6 Timeouts repeat under sustained load | n/a: a `Read` time-out starts no goroutine and leaves no queue or reservation; it unregisters the call before returning |
| C7 A result arrives after its deadline, session end or `Close` | n/a: no callback result is applied; I/O after `Close` returns `ErrClosed` (`TestIOAfterCloseReturnsErrClosed`) |
| C8 An observer or event consumer blocks or fails during a state change | n/a: no observer, event consumer or logger; failures are returned as errors ([ERRORS.md](ERRORS.md)) |
| C9 A store commits and then fails or stops responding | n/a: no store or persistence |
| C10 A callback panics or calls `runtime.Goexit` during a concurrent mutation | n/a: no callback, so no lock can be left held by one |
| C11 Shutdown while a callback is abandoned | n/a: no callback to abandon. `Close` waits only for the library's own woken system calls and, under DTR/DSR flow control, for one sample of its own sampler (package documentation, "Timeouts and Close") |
| C12 No callback is configured | n/a: nothing can be configured |

### Security-event admission (OBS-R03)

OBS-R03 (policy 1.11) asks that ordinary observation traffic cannot exhaust the capacity a library-owned observation or notification mechanism keeps for security-relevant events. go-serial has no such mechanism: no logger, metrics hook, observer or event queue, as above. Nothing in it admits, queues or drops an observation, so the rule has no mechanism to test.

## Coverage policy

The gate is 90%: `coverage-min` in [ci.yml](.github/workflows/ci.yml) and `COVER_MIN` in the [Makefile](Makefile). Never lower it.

`make coverage` passes `-coverpkg` for all packages but `example`, and writes `coverage.out` and `coverage.txt`. CI excludes the same package with `test-exclude-regex` and sets no `coverpkg`.

| Excluded | Justification |
|---|---|
| `example/` | Demo program; it needs a serial device |

Coverage is measured on the host. A Linux run does not count Windows, macOS or BSD files, because their build constraints exclude them.

## Fuzzing

Targets are in `chaos_fuzz_test.go`, `chaos_fuzz_posix_test.go` and `device_name_test.go`, and `make fuzz` discovers them. CI runs each for 10 seconds. The flow control is fuzzed in `FuzzParseFlowControl`, `FuzzTextRoundTrip`, `FuzzConfigValidate` (never valid as RTS/CTS with RS-485) and `FuzzTermiosAgreesWithValidate` (the termios built carries the flow control asked for; DTR/DSR is refused with `ErrUnsupportedPlatform`).

When a fuzz run fails:

1. Go writes the input to `testdata/fuzz/<FuzzName>/`. Commit that file with the fix; `go test` then replays it on every run.
2. Reproduce with `go test -run '<FuzzName>/<file>' .`
3. Fix the code, confirm the replay passes, and add a test by name for the behaviour if it is not obvious from the corpus entry.

## When CI runs

| Event | Workflow | What runs |
|---|---|---|
| Pull request | `pr.yml` | `docs.yml` (docsync, otfabric-policy) always; `ci.yml` unless every changed file is documentation; then `OT Fabric Required Checks` |
| Push to a branch | none | nothing; dispatch `ci.yml` to test a branch without a pull request |
| Push to `main` | `docs.yml` | the light checks; the merged commit was tested as the pull request's merge commit |
| Schedule | `nightly.yml` | the scheduled runs, on `main` |
| Release | `release.yml` | the release workflow tests the release commit again |

Documentation means an added or modified `*.md` file outside `.github/`, `testdata/` and `vendor/`, other than `AGENTS.md` and `CLAUDE.md`. A deleted or renamed document, or any other file, runs everything. `OT Fabric Required Checks` fails unless every job that applies succeeded; its summary lists them.

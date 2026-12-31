# Vendored: Ktor's WinHttp engine

A copy of `ktor-client/ktor-client-winhttp/windows/src/io/ktor/client/engine/winhttp` at Ktor's
tag `3.6.1` (commit `26cc0037c9f671bbd090633aa2880badb7045855`), for fixes Ktor has not
released, and the WebSocket keepalive interval, which Ktor's engine sets no way: all 15 files of
the engine, each of which another uses, and nothing else.

License: Apache License 2.0, as Ktor's `LICENSE` at that tag says and each file's header, kept as
Ktor wrote it, names: "Copyright 2014-2022 JetBrains s.r.o and contributors. Use of this source
code is governed by the Apache 2.0 license." `LICENSE` beside this file is Ktor's, as it stands at
that tag, as the license's section 4(a) asks of a copy, and the build packs the same file into
the mingwX64 klib, the copy in object form, as `META-INF/ktor-winhttp/LICENSE`
(`scripts/kt-consumer-check` fails a staged klib without it). Each file's header gains one
line under Ktor's saying it is modified from Ktor 3.6.1, as section 4(b) asks. Ktor has no
NOTICE file at that tag.

Changed from Ktor's:

- the package, `io.ktor.client.engine.winhttp` to `com.basecamp.hey.winhttp`, so it builds beside
  Ktor's own engine, which stays a dependency for code outside the SDK that asks Ktor for one;
- every declaration `internal`, so none of it is the SDK's API;
- no registration in Ktor's engine list, so `HttpClient {}` still picks Ktor's own;
- each WinHttp status handler resumes its continuation only once;
- the handlers of a connection are kept under one lock (`Handlers`);
- each handle, the request's and the WebSocket's, carries a context of its own
  (`WinHttpHandleContext`), freed at that handle's `HANDLE_CLOSING`, and a closed request's
  handle keeps its callback for that status;
- an upgraded WebSocket keeps WinHttp's keepalive at 15 s, its least, where WinHttp's default is
  30 s, the silence limit of HEY's sync socket (`WinHttpRequest.keepAlive`);
- only a 101 response completes a WebSocket upgrade; every refusal keeps its HTTP status and
  headers, so a WebSocket transport built on it can ask for a token refresh or honor
  `Retry-After`.
- each request's handle takes that request's timeouts, where Ktor's set them once, on the
  session, from whichever request came first: a client's storage upload asks for no socket
  timeout and its API requests for the client's, and both go through one session; an infinite
  timeout reaches WinHttp as -1 by saying so rather than by `Long.MAX_VALUE.toInt()` wrapping;
- `DATA_AVAILABLE`'s byte count is read as the `DWORD` WinHttp hands it, not eight bytes;
- a WebSocket send or shutdown that fails reports the error its WinHttp call returned, not the
  thread's last error, which those calls do not set;
- a response's headers are read whatever the thread's last error says after the call that asks
  their length, which fails by design: the length it gives tells it from a real failure
  (`WinHttpRequest.getHeader`).

The continuation and handle changes prevent crashes. Every operation registers its handlers in one map, keyed by status alone, so
a request's or a WebSocket send's own handler and the shared `RequestError` one can both fire for
the same operation, and the operation's own resumed with no check. When the server resets or
closes the connection while a request or a frame is in flight, the second resume throws
`IllegalStateException` inside WinHttp's callback, where nothing catches it, and the process
aborts. The map those handlers sit in was a plain one, which an operation's coroutine writes while
WinHttp's callback threads read it and a close clears it.

Ktor freed a request's one context as the request closed, while WinHttp still calls back with
it until each handle's `HANDLE_CLOSING`: a WebSocket's receive that its close cancelled, among
others, came back with a context already freed, and the process crashed reading it (a segmentation
fault in mingwX64 tests of a WebSocket client built on this engine).

Ktor told a header length's expected failure from a real one by `GetLastError`, in a native call
of its own. The Kotlin runtime can make Win32 calls between the two, a collection's among them, and
leave 0 there. Ktor then threw away a whole response the server had sent, as
`IllegalStateException: Unable to query response headers length: Success. Error 0 (0x80070000)`,
though the server had done what the request asked. Under Wine, with collections forced beside the
requests, Ktor's code lost 27 of 120,000 responses and this one none of 120,000.

Ktor tries to complete the WebSocket upgrade even after a 401. WinHTTP then throws an upgrade
error before the transport hears that refusal. The plain request the transport asks next goes
up with `Connection: Keep-Alive`, which HEY rejects with 400 before authentication. Returning
non-101 responses through the HTTP path keeps the original refusal and its headers.

`HeyClient` uses this engine on Windows for every request, and `HeyEngine.factory` hands it to an
app's own Ktor clients, its WebSocket ones among them. Drop the copy, and go back to Ktor's engine,
once a Ktor release resumes each operation once in `WinHttpRequest` and `WinHttpWebSocket`, keeps
each handle's context until its `HANDLE_CLOSING`, returns refused upgrades as HTTP responses,
sets a WebSocket's keepalive interval or lets a caller set it (Ktor's own engine keeps WinHttp's
30 s), and sets each request's timeouts on its own handle, since the client's storage upload
depends on its own, and reads a response's headers without asking `GetLastError` whether their
length came. The changes to `DATA_AVAILABLE` and to a failed WebSocket send or shutdown are
corrections of what memory a read touches and what a failure reads; neither changes what a caller sees, so they don't hold the copy
back on their own.

Left as Ktor has it: WinHttp answers a peer's pings and sends the keepalive itself, and hands
neither pings nor pongs to the engine, so a `Frame.Ping` or `Frame.Pong` sent on the socket goes
out as a binary message, and a Ktor `pingInterval` times a healthy connection out. A WebSocket
client on this engine leaves `pingInterval` unset and relies on the keepalive above.

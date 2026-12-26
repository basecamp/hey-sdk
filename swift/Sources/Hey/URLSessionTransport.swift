import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

/// Long enough never to be the one that fires, and small enough for Linux to convert to whole
/// milliseconds without overflowing.
private let never: TimeInterval = 365 * 24 * 60 * 60

/// A duration in seconds, as Dispatch takes it.
private func seconds(_ duration: Duration) -> Double {
    Double(duration.components.seconds) + Double(duration.components.attoseconds) / 1e18
}

/// The transport the SDK ships, over `URLSession`. Redirects are never followed, the body is
/// read as it arrives and the task is cancelled on the first byte past the limit, and no
/// cookie is stored or sent: the client decides what goes on each request.
///
/// The timeout covers the whole exchange, from sending the request to the last byte of the body,
/// and is kept by the transport rather than by `URLSession`: on Linux, `URLSession` rounds its
/// intervals down to whole seconds, so half a second would time out at once.
///
/// An attachment's upload to its storage URL is the exception: it is bounded wherever no bytes
/// move and never as a whole, so a large file on a slow link still goes. See `StorageHopBounds`.
public final class URLSessionTransport: Transport, @unchecked Sendable {
    private let session: URLSession
    private let delegate: Delegate
    private let timeout: Duration?
    private let storageBounds: StorageHopBounds

    /// A transport whose requests time out after `timeout`, or never for `nil`.
    public convenience init(timeout: Duration? = HeyConfig.defaultTimeout) {
        self.init(timeout: timeout, protocolClasses: nil)
    }

    /// A transport whose session loads through `protocolClasses` when given: the seam tests use to
    /// answer from a `URLProtocol` while every other part of the transport runs as shipped.
    ///
    /// `storageBounds` shortens a storage hop's bounds for a test, which would otherwise wait
    /// minutes; `proxy` sends the session through a proxy, for a test of the connect bound.
    init(
        timeout: Duration?, protocolClasses: [AnyClass]?, storageBounds: StorageHopBounds = .shipped,
        proxy: [AnyHashable: Any]? = nil
    ) {
        let configuration = URLSessionConfiguration.ephemeral
        if let protocolClasses { configuration.protocolClasses = protocolClasses }
        if let proxy { configuration.connectionProxyDictionary = proxy }
        configuration.httpCookieAcceptPolicy = .never
        configuration.httpShouldSetCookies = false
        configuration.httpCookieStorage = nil
        configuration.urlCache = nil
        configuration.requestCachePolicy = .reloadIgnoringLocalCacheData
        configuration.timeoutIntervalForRequest = never
        configuration.timeoutIntervalForResource = never
        self.timeout = timeout
        self.storageBounds = storageBounds
        let delegate = Delegate()
        self.delegate = delegate
        self.session = URLSession(configuration: configuration, delegate: delegate, delegateQueue: nil)
    }

    deinit {
        session.invalidateAndCancel()
    }

    public func send(
        _ request: HTTPRequest, bodyLimit: @escaping @Sendable (_ status: Int, _ headers: HTTPHeaders) -> Int?
    ) async throws -> HTTPResponse {
        var urlRequest = URLRequest(url: request.url)
        urlRequest.httpMethod = request.method
        urlRequest.httpShouldHandleCookies = false
        for (name, value) in request.headers {
            urlRequest.addValue(value, forHTTPHeaderField: name)
        }
        urlRequest.httpBody = request.body
        if request.storageHop {
            // A request's own interval would idle it out before the stall bound wherever the
            // platform reads it in place of the session's: the watchdog bounds the hop instead.
            urlRequest.timeoutInterval = never
        }

        let task = session.dataTask(with: urlRequest)
        let state = TaskState(bodyLimit: bodyLimit)
        state.sink = request.bodySink
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<HTTPResponse, Error>) in
                state.continuation = continuation
                delegate.register(task, state)
                if Task.isCancelled {
                    task.cancel()
                }
                if request.storageHop {
                    // A storage hop is never bounded as a whole, whatever the timeout: the
                    // watchdog bounds each phase where no bytes move.
                    delegate.startWatchdog(for: task, state, storageBounds, bodySize: request.body?.count ?? 0, url: request.url)
                } else if let timeout {
                    delegate.startDeadline(for: task, state, after: timeout)
                }
                task.resume()
            }
        } onCancel: {
            task.cancel()
        }
    }

    /// What one task has read so far, and where its answer goes.
    fileprivate final class TaskState: @unchecked Sendable {
        let bodyLimit: @Sendable (Int, HTTPHeaders) -> Int?
        var continuation: CheckedContinuation<HTTPResponse, any Error>?
        var status = 0
        var headers = HTTPHeaders()
        var limit: Int?
        var readBody = true
        var body = Data()
        /// Where a success's body goes instead of `body`, and what writing it there threw.
        var sink: BodySink?
        var streaming = false
        var sinkFailure: (any Error)?
        var exceeded = false
        /// Guarded by the delegate's lock: the deadline fires on a queue of its own.
        var timedOut = false
        var deadline: DispatchWorkItem?
        /// A storage hop's watchdog, guarded by the delegate's lock like the deadline.
        var watchdog: StorageWatchdog?

        init(bodyLimit: @escaping @Sendable (Int, HTTPHeaders) -> Int?) {
            self.bodyLimit = bodyLimit
        }
    }

    fileprivate final class Delegate: NSObject, URLSessionDataDelegate, @unchecked Sendable {
        private let lock = NSLock()
        private var tasks: [Int: TaskState] = [:]

        func register(_ task: URLSessionTask, _ state: TaskState) {
            lock.lock()
            tasks[task.taskIdentifier] = state
            lock.unlock()
        }

        private func state(for task: URLSessionTask) -> TaskState? {
            lock.lock()
            defer { lock.unlock() }
            return tasks[task.taskIdentifier]
        }

        /// The state of a task that has finished, and whether its deadline had passed. The
        /// deadline is called off, so it cannot fire for a task that is no longer running.
        private func finish(_ task: URLSessionTask) -> (TaskState, Bool, HeyError?)? {
            lock.lock()
            defer { lock.unlock() }
            guard let state = tasks.removeValue(forKey: task.taskIdentifier) else { return nil }
            state.deadline?.cancel()
            state.deadline = nil
            state.watchdog?.check?.cancel()
            state.watchdog?.check = nil
            return (state, state.timedOut, state.watchdog?.fired)
        }

        /// Arms a storage hop's watchdog: from now, it fails the hop once no bytes have moved for
        /// the phase's bound. A hop with a body is connecting until the transport takes its first
        /// bytes; one without is waiting for its answer from the start, since nothing tells its
        /// connection apart from that wait.
        func startWatchdog(for task: URLSessionTask, _ state: TaskState, _ bounds: StorageHopBounds, bodySize: Int, url: URL) {
            lock.lock()
            state.watchdog = StorageWatchdog(bounds: bounds, bodySize: bodySize, url: url, now: .now)
            lock.unlock()
            scheduleCheck(for: task, state, after: bodySize > 0 ? bounds.connect : bounds.stall)
        }

        private func scheduleCheck(for task: URLSessionTask, _ state: TaskState, after delay: Duration) {
            let item = DispatchWorkItem { [weak self, weak task] in
                guard let self, let task else { return }
                self.checkWatchdog(task, state)
            }
            lock.lock()
            let running = tasks[task.taskIdentifier] === state && state.watchdog != nil
            if running { state.watchdog?.check = item }
            lock.unlock()
            guard running else { return }
            DispatchQueue.global().asyncAfter(deadline: .now() + seconds(delay), execute: item)
        }

        /// Fails the hop when its phase's bound has passed since bytes last moved, and otherwise
        /// looks again once it would have.
        private func checkWatchdog(_ task: URLSessionTask, _ state: TaskState) {
            lock.lock()
            guard tasks[task.taskIdentifier] === state, let watchdog = state.watchdog, watchdog.fired == nil else {
                lock.unlock()
                return
            }
            let remaining = watchdog.remaining(at: .now)
            if remaining <= .zero { watchdog.fired = watchdog.timeout }
            lock.unlock()
            if remaining <= .zero {
                // Recorded before the cancel, so the cancellation it brings is read as the stall
                // rather than as the caller's.
                task.cancel()
            } else {
                scheduleCheck(for: task, state, after: remaining)
            }
        }

        /// Bytes moved on a storage hop, which re-arms its watchdog, and the phase it has reached.
        private func progress(_ task: URLSessionTask, _ phase: StoragePhase?) {
            lock.lock()
            let state = tasks[task.taskIdentifier]
            let connected = state?.watchdog?.progress(to: phase, at: .now) == true
            if connected {
                state?.watchdog?.check?.cancel()
                state?.watchdog?.check = nil
            }
            lock.unlock()
            if connected, let state, let watchdog = state.watchdog {
                scheduleCheck(for: task, state, after: watchdog.bounds.stall)
            }
        }

        func urlSession(
            _ session: URLSession, task: URLSessionTask, didSendBodyData bytesSent: Int64, totalBytesSent: Int64,
            totalBytesExpectedToSend: Int64
        ) {
            lock.lock()
            let size = tasks[task.taskIdentifier]?.watchdog?.bodySize ?? 0
            lock.unlock()
            // The body's own size says when it is all taken: what the session expects to send can be
            // unknown.
            progress(task, totalBytesSent >= Int64(size) ? .awaiting : .sending)
        }

        func startDeadline(for task: URLSessionTask, _ state: TaskState, after timeout: Duration) {
            let item = DispatchWorkItem { [weak self, weak task] in
                guard let self, let task else { return }
                self.lock.lock()
                let running = self.tasks[task.taskIdentifier] === state
                if running { state.timedOut = true }
                self.lock.unlock()
                if running { task.cancel() }
            }
            lock.lock()
            state.deadline = item
            lock.unlock()
            let interval = seconds(timeout)
            // Past a century there is nothing to schedule, and nothing Dispatch could represent.
            guard interval < 100 * 365 * 24 * 60 * 60 else { return }
            DispatchQueue.global().asyncAfter(deadline: .now() + interval, execute: item)
        }

        func urlSession(
            _ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
            newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void
        ) {
            // The client follows redirects itself.
            completionHandler(nil)
        }

        func urlSession(
            _ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
            completionHandler: @escaping @Sendable (URLSession.ResponseDisposition) -> Void
        ) {
            progress(dataTask, .receiving)
            if let state = state(for: dataTask), let http = response as? HTTPURLResponse {
                state.status = http.statusCode
                var headers = HTTPHeaders()
                for (name, value) in http.allHeaderFields {
                    headers.add(String(describing: name), String(describing: value))
                }
                state.headers = headers
                state.limit = state.bodyLimit(http.statusCode, headers)
                state.streaming = state.sink != nil && (200...299).contains(http.statusCode)
                state.readBody = state.limit != nil || state.streaming
                if !state.readBody {
                    // A body the client will not look at is let go rather than read.
                    completionHandler(.cancel)
                    return
                }
            }
            completionHandler(.allow)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
            progress(dataTask, nil)
            if let state = state(for: dataTask), state.streaming, let sink = state.sink {
                guard state.sinkFailure == nil else { return }
                do {
                    try sink.write(data)
                } catch {
                    state.sinkFailure = error
                    dataTask.cancel()
                }
                return
            }
            guard let state = state(for: dataTask), state.readBody, !state.exceeded, let limit = state.limit else { return }
            let room = limit + 1 - state.body.count
            if data.count >= room {
                state.body.append(data.prefix(max(room, 0)))
                if state.body.count > limit {
                    state.exceeded = true
                    // Let the rest go here and now rather than read what will be refused.
                    dataTask.cancel()
                }
            } else {
                state.body.append(data)
            }
        }

        func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
            guard let (state, timedOut, stalled) = finish(task), let continuation = state.continuation else { return }
            state.continuation = nil
            if let failure = state.sinkFailure {
                // The file could not take the body: that is the failure, not the cancellation it
                // caused.
                continuation.resume(returning: HTTPResponse(
                    status: state.status, headers: state.headers, body: Data(), interruption: failure))
                return
            }
            if let stalled, !state.exceeded {
                // Read before the error, which is the cancellation the watchdog caused: the hop
                // stalled, and the caller cancelled nothing. Once the status is in it stands, as a
                // body cut short by any other failure does.
                if state.status != 0, state.readBody {
                    continuation.resume(returning: HTTPResponse(
                        status: state.status, headers: state.headers, body: state.body, interruption: stalled))
                } else {
                    continuation.resume(throwing: stalled)
                }
                return
            }
            if timedOut, !state.exceeded {
                // A deadline that passes once the status and headers are in is a body that ended
                // early, reported with them as any other is, so the client can tell what HEY
                // answered: a write's success is not undone by its body stalling.
                if state.status != 0, state.readBody {
                    continuation.resume(returning: HTTPResponse(
                        status: state.status, headers: state.headers, body: state.body,
                        interruption: URLError(.timedOut)))
                } else {
                    continuation.resume(throwing: URLError(.timedOut))
                }
                return
            }
            if state.status != 0, !state.readBody {
                continuation.resume(returning: HTTPResponse(status: state.status, headers: state.headers, body: Data()))
                return
            }
            if state.exceeded {
                continuation.resume(returning: HTTPResponse(
                    status: state.status, headers: state.headers, body: state.body, bodyExceeded: true))
                return
            }
            if let error {
                // Once the status and headers are in, a body that ends early is reported with them,
                // so the client can tell what HEY answered; before that, it is the failure itself.
                if state.status != 0, state.readBody {
                    continuation.resume(returning: HTTPResponse(
                        status: state.status, headers: state.headers, body: state.body, interruption: error))
                } else {
                    continuation.resume(throwing: error)
                }
                return
            }
            continuation.resume(returning: HTTPResponse(
                status: state.status, headers: state.headers, body: state.readBody ? state.body : Data()))
        }
    }
}

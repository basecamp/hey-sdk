import Foundation
import XCTest

@testable import Hey

private let habitJSON = #"{"type":"Calendar::Habit","id":1}"#

/// Read-your-writes tokens and idempotency keys (docs/write-consistency.md): what the shared
/// conformance cases cannot drive, since they run one call at a time against a real clock.
final class WriteConsistencyTests: XCTestCase {
    private let habit = HabitRequestContent(calendarHabit: HabitPayload(name: "Run"))
    private let message = CreateMessageRequestContent(actingSenderId: 1, message: MessagePayload(subject: "Hi", content: "Hello"))

    private func token(_ value: String) -> (String, String) { ("Fresh-After", value) }
    private let honored = ("Idempotency-Key-Honored", "?1")

    /// A clock the test moves by hand.
    private final class ManualClock: @unchecked Sendable {
        private let lock = NSLock()
        private var now: Duration = .seconds(100)
        func advance(_ by: Duration) { lock.withLock { now += by } }
        var read: @Sendable () -> Duration { { [self] in lock.withLock { now } } }
    }

    // MARK: - The jar

    func testOverlappingWritesAnsweredInReverseOrderKeepBothTokens() async throws {
        let hey = MockHey(respond: { index, _ in
            index == 0 ? Answer(status: 201, body: habitJSON, headers: [("Fresh-After", "v1.a")])
                : index == 1 ? Answer(status: 201, body: habitJSON, headers: [("Fresh-After", "v1.b")]) : ok("[]")
        })
        // Both writes are in flight before either is answered, and the first is answered last.
        hey.hold = { [hey] index, _ in
            while hey.requests.count < 2 { try? await Task.sleep(for: .milliseconds(5)) }
            if index == 0 { try? await Task.sleep(for: .milliseconds(100)) }
        }
        let client = try hey.client()
        let body = habit
        async let first: CreateHabitResponseContent = client.habits.create(body: body)
        async let second: CreateHabitResponseContent = client.habits.create(body: body)
        _ = try await (first, second)
        XCTAssertEqual(client.freshAfter.tokens(), ["v1.b", "v1.a"])
        hey.hold = nil
        _ = try await client.boxes.list()
        XCTAssertEqual(hey.requests[2].header("Fresh-After"), "v1.b, v1.a")
    }

    func testSerialWritesKeepEachToken() async throws {
        let hey = mockHey(
            Answer(status: 201, body: habitJSON, headers: [token("v1.a")]), Answer(status: 201, body: habitJSON, headers: [token("v1.b")]), ok("[]"))
        let client = try hey.client()
        _ = try await client.habits.create(body: habit)
        _ = try await client.habits.create(body: habit)
        _ = try await client.boxes.list()
        XCTAssertEqual(hey.requests[2].header("Fresh-After"), "v1.a, v1.b")
        XCTAssertEqual(hey.requests[2].header("Cache-Control"), "no-cache")
        XCTAssertNil(hey.requests[1].header("Fresh-After"), "a write never carries a token")
    }

    func testEveryPageOfAWalkCarriesTheToken() async throws {
        let hey = mockHey(
            Answer(status: 201, body: habitJSON, headers: [token("v1.a")]),
            ok("[]", [("Link", #"</boxes.json?page=2>; rel="next""#)]),
            ok("[]", [("Link", #"</boxes.json?page=3>; rel="next""#)]),
            ok("[]"))
        let client = try hey.client()
        _ = try await client.habits.create(body: habit)
        let first = try await client.boxes.list()
        try await client.eachPage(first) { _ in true }
        XCTAssertEqual(hey.requests.count, 4)
        for request in hey.requests.dropFirst() {
            XCTAssertEqual(request.header("Fresh-After"), "v1.a", request.url.absoluteString)
        }
    }

    func testRequireHoldsEveryPageOfAWalk() async throws {
        let fresh = ("Freshness", "fresh")
        let hey = mockHey(
            Answer(status: 201, body: habitJSON, headers: [token("v1.a")]),
            ok("[]", [("Link", #"</boxes.json?page=2>; rel="next""#), fresh]),
            ok("[]", [("Freshness", "stale")]))
        let client = try hey.client()
        _ = try await client.habits.create(body: habit)
        let first = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
        do {
            _ = try await client.nextPage(first)
            XCTFail("a stale page of a require walk must fail")
        } catch let error as NotConfirmedError {
            XCTAssertEqual(error, NotConfirmedError(freshness: .stale, httpStatus: 200))
            XCTAssertFalse(error.isRetryable)
            XCTAssertEqual(error.exitCode, 7)
        }
        XCTAssertEqual(hey.requests.count, 3, "a read that is not confirmed is never resent")
    }

    func testTheJarHoldsFourAndTheHeaderFits2048Bytes() throws {
        let jar = FreshAfterJar(clock: ContinuousClock().monotonicNow)
        for name in ["a", "b", "c", "d", "e"] { try jar.absorb("v1.\(name)") }
        XCTAssertEqual(jar.tokens(), ["v1.b", "v1.c", "v1.d", "v1.e"])
        XCTAssertEqual(jar.requestHeader(), "v1.b, v1.c, v1.d, v1.e")

        jar.clear()
        XCTAssertEqual(jar.tokens(), [])
        XCTAssertNil(jar.requestHeader())
        let long = (0..<4).map { String(repeating: Character(String($0)), count: 512) }
        for value in long { try jar.absorb(value) }
        // Four 512-byte tokens and three separators are 2,054 bytes: the oldest is left off.
        XCTAssertEqual(jar.requestHeader(), long.dropFirst().joined(separator: ", "))
        XCTAssertEqual(jar.tokens().count, 4, "leaving one off the header drops nothing")
    }

    func testAbsorbRefusesAValueOutsideTheGrammarAndANewerTokenReplacesNoOlderOne() throws {
        let jar = FreshAfterJar(clock: ContinuousClock().monotonicNow)
        for bad in ["", "v1 a", "v1.a,v1.b", "café", String(repeating: "a", count: 513)] {
            XCTAssertThrowsError(try jar.absorb(bad)) { error in
                XCTAssertEqual((error as? HeyError)?.code, HeyError.codeUsage, bad)
            }
        }
        try jar.absorb("v1.a")
        try jar.absorb("v1.b")
        XCTAssertEqual(jar.tokens(), ["v1.a", "v1.b"], "an absorbed token replaces nothing")
        try jar.absorb("v1.c")
        jar.capture("v1.d")
        XCTAssertEqual(jar.tokens(), ["v1.a", "v1.b", "v1.c", "v1.d"], "a captured token replaces no older one")
        jar.capture("v1.b")
        XCTAssertEqual(jar.tokens(), ["v1.a", "v1.c", "v1.d", "v1.b"], "an equal token moves to the newest")
        jar.capture("v1.e")
        XCTAssertEqual(jar.tokens(), ["v1.c", "v1.d", "v1.b", "v1.e"], "the earliest received goes past four")
    }

    func testATokenExpires15SecondsAfterItArrived() throws {
        let clock = ManualClock()
        let jar = FreshAfterJar(clock: clock.read)
        try jar.absorb("v1.a")
        clock.advance(.seconds(10))
        try jar.absorb("v1.b")
        clock.advance(.milliseconds(4_999))
        XCTAssertEqual(jar.tokens(), ["v1.a", "v1.b"])
        clock.advance(.milliseconds(1))
        XCTAssertEqual(jar.tokens(), ["v1.b"])
        clock.advance(.seconds(10))
        XCTAssertNil(jar.requestHeader())
    }

    func testATokenStampedAfterTheReadersNowIsNotDropped() throws {
        // A capture that lands between a reader's clock read and its prune would be dated after
        // the reader's `now`; such an entry is young, not expired, and must survive the prune.
        let clock = ManualClock()
        let reader = FreshAfterJar(clock: clock.read)
        try reader.absorb("v1.future")
        clock.advance(.seconds(-1))
        XCTAssertEqual(reader.tokens(), ["v1.future"], "an entry dated after now is never dropped")
        clock.advance(.seconds(16))
        XCTAssertEqual(reader.tokens(), [], "it still expires 15 s after it arrived")
    }

    func testConcurrentCapturesAndReadsLoseNoLiveToken() async throws {
        let jar = FreshAfterJar(clock: ContinuousClock().monotonicNow)
        await withTaskGroup(of: Void.self) { group in
            for i in 0..<200 {
                group.addTask { jar.capture("v1.t\(i % 4)") }
                group.addTask { _ = jar.tokens() }
            }
        }
        XCTAssertEqual(Set(jar.tokens()), ["v1.t0", "v1.t1", "v1.t2", "v1.t3"])
    }

    func testAnExpiredTokenIsNotSent() async throws {
        let clock = ManualClock()
        let hey = mockHey(Answer(status: 201, body: habitJSON, headers: [token("v1.a")]), ok("[]"))
        let client = try hey.client(clock: clock.read)
        _ = try await client.habits.create(body: habit)
        clock.advance(.seconds(15))
        _ = try await client.boxes.list()
        XCTAssertNil(hey.requests[1].header("Fresh-After"))
        XCTAssertNil(hey.requests[1].header("Cache-Control"))
    }

    func testAnOffOriginAnswerIsNotCapturedAndCarriesNoToken() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "https://storage.example.com/blob")]),
            ok("{}", [token("v1.off"), ("Freshness", "invalid")]))
        let client = try hey.client()
        try client.freshAfter.absorb("v1.a")
        try await client.execute(client.request(.get, "/somewhere"))
        XCTAssertEqual(hey.requests[0].header("Fresh-After"), "v1.a")
        XCTAssertNil(hey.requests[1].header("Fresh-After"), "no token leaves the origin")
        XCTAssertNil(hey.requests[1].header("Cache-Control"))
        XCTAssertEqual(client.freshAfter.tokens(), ["v1.a"], "another origin's answer neither adds nor drops a token")
    }

    func testAHopOnTheOriginCarriesTheTokenItsRedirectBrought() async throws {
        let hey = mockHey(status(302, nil, [("Location", "/elsewhere"), token("v1.b")]), ok("{}"))
        let client = try hey.client()
        try client.freshAfter.absorb("v1.a")
        try await client.execute(client.request(.get, "/somewhere"))
        XCTAssertEqual(hey.requests.count, 2)
        XCTAssertEqual(hey.requests[0].header("Fresh-After"), "v1.a")
        XCTAssertEqual(hey.requests[1].url.path, "/elsewhere")
        XCTAssertEqual(hey.requests[1].header("Fresh-After"), "v1.a, v1.b", "the hop carries what the jar holds now")
        XCTAssertEqual(hey.requests[1].header("Cache-Control"), "no-cache")
    }

    func testARequireReadAnsweredOffOriginIsNotConfirmed() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "https://storage.example.com/blob")]),
            ok("{}", [("Freshness", "fresh")]))
        let client = try hey.client()
        var read = client.request(.get, "/somewhere")
        read.requestOptions(RequestOptions(freshness: .require))
        do {
            try await client.execute(read)
            XCTFail("another origin's Freshness speaks for nothing")
        } catch let error as NotConfirmedError {
            XCTAssertEqual(error.freshness, .unknown)
        }
    }

    func testOptionsAppliedForSomethingElseKeepARequire() async throws {
        let hey = mockHey(ok("{}"))
        let client = try hey.client()
        var read = client.request(.get, "/somewhere")
        read.requestOptions(RequestOptions(freshness: .require))
        read.requestOptions(RequestOptions(noRetry: true))
        do {
            try await client.execute(read)
            XCTFail("an unconfirmed read under .require fails, whatever options came after")
        } catch let error as NotConfirmedError {
            XCTAssertEqual(error.freshness, .unknown)
        }
        var omitted = client.request(.get, "/somewhere")
        omitted.requestOptions(RequestOptions(freshness: .require))
        omitted.requestOptions(RequestOptions(freshness: .omit))
        XCTAssertEqual(omitted.sentOptions.freshness, .omit, "a mode named outright still replaces it")
    }

    func testTheJarIsSharedWithAnAccountScopedClient() async throws {
        let hey = mockHey(ok(identityJSON), Answer(status: 201, body: habitJSON, headers: [token("v1.scoped")]), ok("[]"))
        let root = try hey.client()
        let scoped = try await root.forAccount(42)
        _ = try await scoped.habits.create(body: habit)
        XCTAssertTrue(root.freshAfter === scoped.freshAfter)
        _ = try await root.boxes.list()
        XCTAssertEqual(hey.requests[2].header("Fresh-After"), "v1.scoped")
    }

    func testAStaleAnswerKeepsTheEntryHeldThoughItSaysNoStore() async throws {
        let cache = InMemoryCache()
        let hey = mockHey(
            ok(#"[{"id":1,"kind":"imbox","name":"Imbox"}]"#, [("ETag", #""e1""#)]),
            ok(#"[{"id":2,"kind":"imbox","name":"Imbox"}]"#, [("ETag", #""e2""#), ("Freshness", "stale"), ("Cache-Control", "private, no-store")]),
            status(304, nil, [("ETag", #""e1""#)]))
        let client = try hey.client(cache: cache) { $0.enableCache = true }
        _ = try await client.boxes.list()
        let stale = try await client.boxes.list()
        XCTAssertEqual(stale.value.first?.id, 2, "the stale answer is returned")
        let held = try await client.boxes.list()
        XCTAssertEqual(hey.requests[2].header("If-None-Match"), #""e1""#, "the entry held before the stale answer stays")
        XCTAssertEqual(held.value.first?.id, 1)
    }

    func testRequireReadsThe304sOwnFreshnessNotTheEntrys() async throws {
        let cache = InMemoryCache()
        let hey = mockHey(
            ok("[]", [("ETag", #""e1""#), ("Freshness", "fresh")]),
            status(304, nil, [("ETag", #""e1""#)]),
            status(304, nil, [("ETag", #""e1""#), ("Freshness", "fresh")]))
        let client = try hey.client(cache: cache) { $0.enableCache = true }
        _ = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
        do {
            _ = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
            XCTFail("a 304 that says nothing confirms nothing")
        } catch let error as NotConfirmedError {
            XCTAssertEqual(error, NotConfirmedError(freshness: .unknown, httpStatus: 200))
        }
        _ = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
    }

    func testRequireHoldsAnEmptyAnswerToFreshnessToo() async throws {
        let hey = mockHey(status(404), status(404, nil, [("Freshness", "stale")]), status(404, nil, [("Freshness", "fresh")]))
        let client = try hey.client()
        let require = RequestOptions(freshness: .require)
        for expected in [NotConfirmedError.Freshness.unknown, .stale] {
            do {
                _ = try await client.timeTracks.getOngoing(requestOptions: require)
                XCTFail("an empty answer not marked fresh is not confirmed")
            } catch let error as NotConfirmedError {
                XCTAssertEqual(error, NotConfirmedError(freshness: expected, httpStatus: 404))
            }
        }
        let confirmed = try await client.timeTracks.getOngoing(requestOptions: require)
        XCTAssertNil(confirmed, "a fresh empty answer is nothing there")
        XCTAssertEqual(hey.requests.count, 3, "never resent")
    }

    // MARK: - Keys

    func testAMintedKeyIsAQuotedLowercaseUUIDv7() {
        let now = Date(timeIntervalSince1970: 1_700_000_000.123)
        let key = IdempotencyKey.mint(now: now) { bytes in
            for i in bytes.indices { bytes[i] = 0xFF }
        }
        // 1_700_000_000_123 ms is 0x018bcfe5687b; then version 7, 12 random bits, variant 10, 62.
        XCTAssertEqual(key, #""018bcfe5-687b-7fff-bfff-ffffffffffff""#)
        let zero = IdempotencyKey.mint(now: now) { bytes in
            for i in bytes.indices { bytes[i] = 0 }
        }
        XCTAssertEqual(zero, #""018bcfe5-687b-7000-8000-000000000000""#)
        XCTAssertNotEqual(IdempotencyKey.mint(), IdempotencyKey.mint())
    }

    func testACreateCarriesAKeyAndOtherRequestsDoNot() async throws {
        let hey = mockHey(Answer(status: 201, body: habitJSON), ok("[]"), status(204))
        let client = try hey.client()
        _ = try await client.habits.create(body: habit)
        _ = try await client.boxes.list()
        try await client.sendVoid(client.form(.post, "/snippets"))
        XCTAssertNotNil(hey.requests[0].header("Idempotency-Key"))
        XCTAssertNil(hey.requests[1].header("Idempotency-Key"))
        XCTAssertNil(hey.requests[2].header("Idempotency-Key"), "a form send carries no key")
    }

    func testAConvenienceThatTakesItsRedirectStillKeysItsCreate() async throws {
        let hey = mockHey(ok(""))
        try await hey.client().messages.send(
            MessageContent(subject: "Subject", content: "Body", to: ["someone@example.com"], actingSenderId: 314))
        XCTAssertNotNil(hey.requests[0].header("Idempotency-Key"), "a JSON create carries a key though it takes its redirect")
    }

    func testACallerKeyIsCheckedOnlyWhereItWouldBeSent() async throws {
        let hey = mockHey(ok("[]"))
        _ = try await hey.client().boxes.list(requestOptions: RequestOptions(idempotencyKey: ""))
        XCTAssertEqual(hey.requests.count, 1)
        XCTAssertNil(hey.requests[0].header("Idempotency-Key"))
    }

    func testACallerKeyIsRefusedBeforeAnythingIsSent() async throws {
        let hey = mockHey()
        let client = try hey.client()
        for bad in ["", String(repeating: "k", count: 258), "tab\tkey", "café"] {
            do {
                _ = try await client.habits.create(body: habit, requestOptions: RequestOptions(idempotencyKey: bad))
                XCTFail("\(bad) must be refused")
            } catch let error as HeyError {
                XCTAssertEqual(error.code, HeyError.codeUsage)
            }
        }
        XCTAssertEqual(hey.requests.count, 0)
    }

    func testNoRetrySendsAKeyedCreateOnceOnAnHonouredOrigin() async throws {
        let hey = mockHey(status(503, nil, [honored]), Answer(status: 201, body: habitJSON))
        let client = try hey.client()
        client.shared.idempotency.observe(status: 200, honored: "?1")
        do {
            _ = try await client.habits.create(body: habit, requestOptions: RequestOptions(noRetry: true))
            XCTFail("expected the 503")
        } catch let error as HeyError {
            XCTAssertEqual(error.httpStatus, 503)
        }
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testAnHonouredOriginResendsUnderTheSameKey() async throws {
        let hey = mockHey(failure(URLError(.networkConnectionLost)), Answer(status: 201, body: habitJSON, headers: [honored]))
        let client = try hey.client()
        client.shared.idempotency.observe(status: 200, honored: "?1")
        _ = try await client.habits.create(body: habit)
        XCTAssertEqual(hey.requests.count, 2, "no probe on a known origin")
        XCTAssertEqual(hey.requests[0].header("Idempotency-Key"), hey.requests[1].header("Idempotency-Key"))
    }

    /// The probe is skipped wherever an honoured origin would not have resent the failure, and
    /// wherever support is already known.
    func testTheProbeIsSkipped() async throws {
        struct Case {
            let name: String
            let failure: any Error
            var options = RequestOptions()
            var support: String??
        }
        let cases = [
            Case(name: "not honoured", failure: URLError(.networkConnectionLost), support: .some(nil)),
            Case(name: "noRetry", failure: URLError(.networkConnectionLost), options: RequestOptions(noRetry: true)),
            Case(name: "a failure to connect", failure: URLError(.cannotConnectToHost)),
            Case(name: "no host", failure: URLError(.cannotFindHost)),
            Case(name: "the caller's cancellation", failure: CancellationError()),
        ]
        for testCase in cases {
            let hey = mockHey(failure(testCase.failure), ok(identityJSON, [honored]), Answer(status: 201, body: habitJSON))
            let client = try hey.client()
            if case let .some(header) = testCase.support { client.shared.idempotency.observe(status: 200, honored: header) }
            do {
                _ = try await client.habits.create(body: habit, requestOptions: testCase.options)
                XCTFail("\(testCase.name): the create's own failure surfaces")
            } catch let error as HeyError {
                XCTAssertFalse(error.isRetryable, "\(testCase.name): a keyed create's network error is not retryable")
            } catch {
                XCTAssertTrue(isCancellation(error), "\(testCase.name): \(error)")
            }
            XCTAssertEqual(hey.requests.count, 1, "\(testCase.name): no probe")
        }
    }

    func testRetriesDisabledSkipTheProbe() async throws {
        let hey = mockHey(failure(URLError(.networkConnectionLost)), ok(identityJSON, [honored]), Answer(status: 201, body: habitJSON))
        let client = try hey.client { $0.enableRetry = false }
        do {
            _ = try await client.habits.create(body: habit)
            XCTFail("expected the network error")
        } catch let error as HeyError {
            XCTAssertEqual(error.code, HeyError.codeNetwork)
        }
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testAProbeThatAdvertisesResendsTheCreate() async throws {
        let hey = mockHey(
            failure(URLError(.timedOut)), ok(identityJSON, [honored, token("v1.probe")]), Answer(status: 201, body: habitJSON, headers: [honored]))
        let client = try hey.client()
        try client.freshAfter.absorb("v1.a")
        _ = try await client.habits.create(body: habit)
        XCTAssertEqual(hey.requests.map(\.path), ["/calendar/habits.json", "/identity.json", "/calendar/habits.json"])
        XCTAssertNil(hey.requests[1].header("Idempotency-Key"))
        XCTAssertNil(hey.requests[1].header("Fresh-After"), "the probe carries no token")
        XCTAssertEqual(hey.requests[0].header("Idempotency-Key"), hey.requests[2].header("Idempotency-Key"))
        XCTAssertEqual(client.freshAfter.tokens(), ["v1.a"], "the probe's token counts for nothing")
        XCTAssertEqual(hey.sleeps.count, 1, "the resend waits the backoff, counting the failed attempt")
    }

    func testAnOpenWorldCreateIsNeverResent() async throws {
        for answer in [status(503, nil, [honored]), failure(URLError(.networkConnectionLost))] {
            for honouredFirst in [true, false] {
                let hey = mockHey(answer, ok(identityJSON, [honored]), Answer(status: 201, body: habitJSON, headers: [honored]))
                let client = try hey.client()
                if honouredFirst { client.shared.idempotency.observe(status: 200, honored: "?1") }
                do {
                    _ = try await client.messages.create(body: message)
                    XCTFail("the create's failure surfaces")
                } catch let error as HeyError {
                    XCTAssertFalse(error.isRetryable && error.code == HeyError.codeNetwork)
                }
                XCTAssertEqual(hey.requests.count, 1, "never resent, never probed")
                XCTAssertNotNil(hey.requests[0].header("Idempotency-Key"), "an open-world create still carries a key")
            }
        }
        XCTAssertTrue(Routes.openWorld.contains(Routes.createMessage.id))
        XCTAssertTrue(Routes.openWorld.contains(Routes.createReply.id))
        XCTAssertFalse(Routes.openWorld.contains(Routes.createHabit.id))
    }

    func testARefusedMintedKeyIsResentOnceWithoutOne() async throws {
        let refusal = #"{"error":"no","code":"idempotency_unsupported"}"#
        let hey = mockHey(status(400, refusal), status(503))
        let client = try hey.client()
        client.shared.idempotency.observe(status: 200, honored: "?1")
        do {
            _ = try await client.habits.create(body: habit)
            XCTFail("expected the 503")
        } catch let error as HeyError {
            XCTAssertEqual(error.httpStatus, 503)
        }
        XCTAssertEqual(hey.requests.count, 2, "the resend without a key is never retried")
        XCTAssertNotNil(hey.requests[0].header("Idempotency-Key"))
        XCTAssertNil(hey.requests[1].header("Idempotency-Key"))
    }

    func testARefusedMintedKeyOnAnOpenWorldCreateIsNotResent() async throws {
        let refusal = #"{"error":"no","code":"idempotency_unsupported"}"#
        for honouredFirst in [true, false] {
            let hey = mockHey(status(400, refusal), ok("{}"))
            let client = try hey.client()
            if honouredFirst { client.shared.idempotency.observe(status: 200, honored: "?1") }
            do {
                _ = try await client.messages.create(body: message)
                XCTFail("the refusal surfaces")
            } catch let error as HeyError {
                XCTAssertEqual(error.httpStatus, 400)
            }
            XCTAssertEqual(hey.requests.count, 1, "an open-world create is never sent again")
        }
    }

    func testOutcomeUnknownCarriesTheKey() async throws {
        let hey = mockHey(status(410, #"{"error":"gone","code":"idempotency_key_expired"}"#, [("X-Request-Id", "req-1")]))
        let client = try hey.client()
        do {
            _ = try await client.habits.create(body: habit, requestOptions: RequestOptions(idempotencyKey: "k-1"))
            XCTFail("expected outcome unknown")
        } catch let error as OutcomeUnknownError {
            XCTAssertEqual(error.idempotencyKey, "k-1")
            XCTAssertEqual(error.httpStatus, 410)
            XCTAssertEqual(error.requestId, "req-1")
            XCTAssertEqual(error.message, "gone")
            XCTAssertEqual(error.code, HeyError.codeAPI)
            XCTAssertEqual(error.exitCode, 7)
            XCTAssertFalse(error.isRetryable)
        }
    }

    /// Once a create has gone out, a failure from anywhere in the call — a later attempt's
    /// signing, the credential refresh a 401 earns, the resend without a refused key — is not
    /// retryable, as the transport's own is not.
    func testEveryFailureAfterACreateWentOutIsNotRetryable() async throws {
        let lost = HeyError.network(message: "lost", retryable: true, detail: ErrorDetail())
        let refusal = #"{"error":"no","code":"idempotency_unsupported"}"#
        struct Case {
            let name: String
            let answers: [Answer]
            let provider: ScriptedProvider
            var honoured = false
        }
        let cases = [
            Case(
                name: "a later attempt's signing",
                answers: [failure(URLError(.networkConnectionLost))],
                provider: ScriptedProvider(onSign: { _, signing in if signing > 1 { throw lost }; return "t" }, onRefresh: { _, _ in false }),
                honoured: true),
            Case(
                name: "the refresh a 401 earns",
                answers: [status(401)],
                provider: ScriptedProvider(onRefresh: { _, _ in throw lost })),
            Case(
                name: "the resend without the refused key",
                answers: [status(400, refusal), failure(URLError(.networkConnectionLost))],
                provider: ScriptedProvider(onRefresh: { _, _ in false })),
            // The keyless resend is its own round of attempts; the call's record that the keyed
            // request went out is not reset by it.
            Case(
                name: "the signing of the resend without the refused key",
                answers: [status(400, refusal)],
                provider: ScriptedProvider(onSign: { _, signing in if signing > 1 { throw lost }; return "t" }, onRefresh: { _, _ in false })),
        ]
        for testCase in cases {
            let hey = MockHey(testCase.answers)
            let client = try hey.client(auth: BearerAuth(tokenProvider: testCase.provider))
            if testCase.honoured { client.shared.idempotency.observe(status: 200, honored: "?1") }
            do {
                _ = try await client.habits.create(body: habit)
                XCTFail("\(testCase.name): the failure surfaces")
            } catch let error as HeyError {
                XCTAssertEqual(error.code, HeyError.codeNetwork, testCase.name)
                XCTAssertFalse(error.isRetryable, "\(testCase.name): the create may have happened")
            }
        }
        // Before anything went out, the signing's failure is as retryable as it was.
        let unsent = ScriptedProvider(onSign: { _, _ in throw lost }, onRefresh: { _, _ in false })
        do {
            _ = try await mockHey(ok("{}")).client(auth: BearerAuth(tokenProvider: unsent)).habits.create(body: habit)
            XCTFail("the signing's failure surfaces")
        } catch let error as HeyError {
            XCTAssertTrue(error.isRetryable, "nothing went out")
        }
    }

    /// A header HEY sends once, repeated, says nothing: `Freshness` confirms no read, support
    /// is not advertised, and no token is captured.
    func testARepeatedConsistencyHeaderIsAmbiguous() async throws {
        let hey = mockHey(
            ok("[]", [("Freshness", "fresh"), ("Freshness", "stale")]),
            ok(identityJSON, [honored, honored]),
            ok("[]", [token("v1.a"), token("v1.b")]))
        let client = try hey.client()
        do {
            _ = try await client.boxes.list(requestOptions: RequestOptions(freshness: .require))
            XCTFail("two Freshness fields confirm nothing")
        } catch let error as NotConfirmedError {
            XCTAssertEqual(error, NotConfirmedError(freshness: .unknown, httpStatus: 200))
        }
        _ = try await client.identity.get()
        XCTAssertEqual(client.shared.idempotency.state, .notHonoured, "a repeated advertisement is not one")
        _ = try await client.boxes.list()
        XCTAssertEqual(client.freshAfter.tokens(), [], "neither of two Fresh-After fields is taken")
    }

    func testSupportIsSharedAndWithdrawnByA2xxWithoutTheHeader() async throws {
        let hey = mockHey(ok(identityJSON), ok(identityJSON, [honored]), ok(identityJSON))
        let root = try hey.client()
        let scoped = try await root.forAccount(42)
        XCTAssertEqual(root.shared.idempotency.state, .notHonoured)
        _ = try await scoped.identity.get()
        XCTAssertEqual(root.shared.idempotency.state, .honoured)
        _ = try await root.identity.get()
        XCTAssertEqual(root.shared.idempotency.state, .notHonoured)
    }
}

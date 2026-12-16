import Foundation
import XCTest

@testable import Hey

/// A strategy that signs with headers of its own naming, as a custom `AuthStrategy` may.
struct APIKeyAuth: AuthStrategy {
    func authenticate(_ request: inout HTTPRequest) async throws {
        request.headers.set("X-Api-Key", "key-123")
        request.headers.set("Authorization", "Bearer secret")
        request.headers.set("Cookie", "session=abc")
    }
}

/// A strategy that signs the method and path, as an HMAC scheme does: a hop to another URL needs
/// a signature of its own.
struct SigningAuth: AuthStrategy {
    func authenticate(_ request: inout HTTPRequest) async throws {
        let path = URLComponents(url: request.url, resolvingAgainstBaseURL: true)?.percentEncodedPath ?? ""
        request.headers.set("X-Signature", "\(request.method) \(path)")
    }
}

/// A provider that counts its refreshes and renews the token each time.
final class CountingProvider: TokenProvider, @unchecked Sendable {
    private let lock = NSLock()
    private var count = 0
    private let renews: Bool

    init(renews: Bool = true) {
        self.renews = renews
    }

    var refreshes: Int { lock.withLock { count } }

    func accessToken() async throws -> String {
        lock.withLock { "token-\(count)" }
    }

    func refresh() async throws -> Bool {
        lock.withLock { count += 1 }
        return renews
    }
}

final class RedirectTests: XCTestCase {
    func testAHopToAnotherOriginGoesOutWithoutAnyHeaderTheStrategySet() async throws {
        let hey = mockHey(status(302, nil, [("Location", "https://files.example.com/boxes.json")]), ok("[]"))
        _ = try await hey.client(auth: APIKeyAuth()).boxes.list()

        XCTAssertEqual(hey.requests.count, 2)
        let hop = hey.requests[1]
        XCTAssertEqual(hop.url.host, "files.example.com")
        XCTAssertNil(hop.header("X-Api-Key"))
        XCTAssertNil(hop.header("Authorization"))
        XCTAssertNil(hop.header("Cookie"))
        XCTAssertEqual(hop.header("Accept"), "application/json")
        XCTAssertEqual(hop.header("User-Agent"), HeyConfig.defaultUserAgent)
    }

    func testAHopOnTheSameOriginKeepsThem() async throws {
        let hey = mockHey(status(302, nil, [("Location", "/boxes/all.json")]), ok("[]"))
        _ = try await hey.client(auth: APIKeyAuth()).boxes.list()

        let hop = hey.requests[1]
        XCTAssertEqual(hop.path, "/boxes/all.json")
        XCTAssertEqual(hop.header("X-Api-Key"), "key-123")
        XCTAssertEqual(hop.header("Authorization"), "Bearer secret")
        XCTAssertEqual(hop.header("Cookie"), "session=abc")
        XCTAssertEqual(hop.headers.values(for: "Authorization").count, 1, "signed once, not twice")
    }

    func testAHopOnHEYKeepsTheAccountScopeWhateverTheLocationSaid() async throws {
        let hey = mockHey(
            ok(identityJSON),
            status(302, nil, [("Location", "/boxes/all.json")]),
            ok("[]"),
            status(302, nil, [("Location", "/boxes/all.json?filtered_account_id=7")]),
            ok("[]"))
        let work = try await hey.client().forAccount(42)
        _ = try await work.boxes.list()
        _ = try await work.boxes.list()

        XCTAssertEqual(hey.requests[1].query("filtered_account_id"), "42")
        XCTAssertEqual(hey.requests[2].query("filtered_account_id"), "42", "the hop is scoped when the Location leaves the filter off")
        XCTAssertEqual(hey.requests[4].query("filtered_account_id"), "42", "and when the Location names another account")
        XCTAssertEqual(hey.requests[4].queryAll("filtered_account_id"), ["42"])
    }

    func testAHopOffHEYCarriesNoAccountScope() async throws {
        let hey = mockHey(ok(identityJSON), status(302, nil, [("Location", "https://files.example.com/export.json")]), ok("[]"))
        _ = try await hey.client().forAccount(42).boxes.list()
        XCTAssertNil(hey.requests[2].query("filtered_account_id"))
    }

    func testAHopDoesNotTakeTheQueryTheRequestWentOutWith() async throws {
        let hey = mockHey(status(302, nil, [("Location", "/moved")]), ok("{}"))
        let client = try hey.client()
        try await client.execute(client.request(.get, "/thing?token=secret"))
        XCTAssertNil(hey.requests[1].query("token"))
        XCTAssertEqual(hey.requests[1].path, "/moved")
    }

    func testARedirectNeitherCarriesNorTakesTheCacheEntryOfTheURLAskedFor() async throws {
        let hey = mockHey(
            ok(#"{"which":"a"}"#, [("ETag", #""x""#)]),
            status(302, nil, [("Location", "/b.json")]),
            ok(#"{"which":"b"}"#, [("ETag", #""x""#)]),
            status(304, nil, [("ETag", #""x""#)]))
        let client = try hey.client { $0.enableCache = true }
        let first = try await client.execute(client.request(.get, "/a")).text()
        XCTAssertEqual(first, #"{"which":"a"}"#)
        let redirected = try await client.execute(client.request(.get, "/a")).text()
        XCTAssertEqual(redirected, #"{"which":"b"}"#, "the answer reached through the redirect is b's")
        XCTAssertNil(hey.requests[2].header("If-None-Match"), "b is not asked to validate a's entry")
        XCTAssertEqual(hey.requests[2].path, "/b.json")
        let again = try await client.execute(client.request(.get, "/a")).text()
        XCTAssertEqual(again, #"{"which":"a"}"#, "a's entry is still a's, not b's")
        XCTAssertEqual(hey.requests[3].header("If-None-Match"), #""x""#)
    }

    func testA401FromAHopThatCarriedNoCredentialsRefreshesNothing() async throws {
        let provider = CountingProvider()
        let hey = mockHey(status(302, nil, [("Location", "https://files.example.com/export.json")]), status(401), ok("[]"))
        await assertThrows(HeyError.codeAuth, try await hey.client(auth: BearerAuth(tokenProvider: provider)).boxes.list())
        XCTAssertEqual(provider.refreshes, 0, "HEY's credentials were not the ones rejected")
        XCTAssertEqual(hey.requests.count, 2, "and nothing is sent again")
    }

    func testAHopOnTheSameOriginIsSignedForWhereItGoes() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "/boxes/all.json")]),
            ok("[]"),
            status(302, nil, [("Location", "https://files.example.com/export.json")]),
            ok("[]"))
        let client = try hey.client(auth: SigningAuth())
        _ = try await client.boxes.list()
        XCTAssertEqual(hey.requests[0].header("X-Signature"), "GET /boxes.json")
        XCTAssertEqual(hey.requests[1].header("X-Signature"), "GET /boxes/all.json", "signed again for the URL the hop goes to")

        _ = try await client.boxes.list()
        XCTAssertNil(hey.requests[3].header("X-Signature"), "a hop off the origin is never signed")
    }

    func testAStrategyThatCannotSignAHopFailsAsItselfAndIsNotResent() async throws {
        final class Failing: AuthStrategy, @unchecked Sendable {
            let lock = NSLock()
            var signings = 0
            func authenticate(_ request: inout HTTPRequest) async throws {
                let count = lock.withLock { signings += 1; return signings }
                if count > 1 { throw TransportFailure(description: "signer offline") }
                request.headers.set("X-Signature", "ok")
            }
        }
        final class Log: HeyHooks, @unchecked Sendable {
            let lock = NSLock()
            var entries: [String] = []
            func onRetry(_ info: RequestInfo, attempt: Int, error: any Error, delay: Duration) { lock.withLock { entries.append("retry") } }
            func onRequestEnd(_ info: RequestInfo, result: RequestResult) { lock.withLock { entries.append("request:\(describe(result.error))") } }
            func onOperationEnd(_ info: OperationInfo, result: OperationResult) { lock.withLock { entries.append("operation:\(describe(result.error))") } }
        }
        let hey = mockHey(status(302, nil, [("Location", "/boxes/all.json")]), ok("[]"))
        let log = Log()
        let client = try hey.client(auth: Failing(), hooks: log)
        do {
            _ = try await client.boxes.list()
            XCTFail("expected the strategy's failure")
        } catch let error as TransportFailure {
            XCTAssertEqual(error.description, "signer offline")
        }
        XCTAssertEqual(hey.requests.count, 1, "the hop is never sent and nothing is resent")
        XCTAssertEqual(log.entries, ["request:signer offline", "operation:signer offline"])
    }

    func testARedirectToNowhereIsTheAnswer() async throws {
        for location in ["", "   "] {
            let hey = mockHey(status(302, nil, [("Location", location)]))
            let error = await assertThrows(HeyError.codeAPI, try await hey.client().boxes.get(boxId: 7))
            XCTAssertEqual(error?.httpStatus, 302)
            XCTAssertEqual(hey.requests.count, 1, "a redirect that names nowhere is not followed anywhere")
        }
    }

    /// A write's redirect is never followed, on its own origin as on any other: the 3xx is the
    /// answer, a non-retryable error carrying its status, and nothing goes to the Location
    /// (basecamp-sdk SPEC §13 "Redirect Handling"). Followed, a 301, 302 or 303 would read the page
    /// it points at as the write's answer, and a 307 or 308 would send the write again there. Nor
    /// is it sent again for a refreshed token: there was no hop to refuse.
    func testAWritesRedirectIsItsAnswer() async throws {
        for method in [HTTPMethod.post, .put, .patch, .delete] {
            for code in [301, 302, 303, 307, 308] {
                for location in ["/moved.json", "https://elsewhere.example.com/moved.json"] {
                    let hey = mockHey(status(code, nil, [("Location", location)]), ok("{}"))
                    let client = try hey.client()
                    var write = client.request(method, "/thing")
                    write.jsonBody(Data(#"{"a":1}"#.utf8))
                    let error = await assertThrows(HeyError.codeAPI, try await client.execute(write))
                    XCTAssertEqual(error?.httpStatus, code, "\(method) \(code) to \(location)")
                    XCTAssertEqual(error?.isRetryable, false)
                    XCTAssertEqual(hey.requests.map(\.method), [method.rawValue], "\(method) \(code) to \(location) is never followed")
                }
            }
        }
        let hey = mockHey(status(303, nil, [("Location", "/contacts/1.json")]), ok(#"{"id":1}"#))
        let body = CreateContactRequestContent(contact: ContactPayload(name: "Jane", emailAddress: SensitiveString("jane@example.com")))
        let error = await assertThrows(HeyError.codeAPI, try await hey.client().contacts.create(body: body))
        XCTAssertEqual(error?.httpStatus, 303)
        XCTAssertEqual(hey.requests.map(\.method), ["POST"], "a generated write follows none either")
    }

    func testTenHopsIsTheMost() async throws {
        let answers = (0...10).map { index in status(302, nil, [("Location", "/hop\(index)")]) }
        let hey = MockHey(answers)
        let error = await assertThrows(HeyError.codeNetwork, try await hey.client().boxes.list())
        XCTAssertEqual(error?.message, "ListBoxes redirected more than 10 times")
        XCTAssertEqual(error?.isRetryable, false)
        XCTAssertEqual(hey.requests.count, 11)
    }

    /// A hop from https down to plain http is never taken, to this machine or off it, and the
    /// 3xx is the answer: a 307 or 308 would resend the body in the clear.
    func testAHopFromHTTPSDownToHTTPIsTheAnswer() async throws {
        for code in [301, 302, 303, 307, 308] {
            for location in ["http://files.example.com/thing.json", "http://localhost:3000/thing.json", "HTTP://files.example.com/thing.json"] {
                let hey = mockHey(status(code, nil, [("Location", location)]), ok("{}"))
                let client = try hey.client()
                var put = client.request(.put, "/thing")
                put.jsonBody(Data(#"{"secret":"BODY"}"#.utf8))
                let error = await assertThrows(HeyError.codeAPI, try await client.execute(put))
                XCTAssertEqual(error?.httpStatus, code, "\(code) to \(location)")
                XCTAssertEqual(error?.isRetryable, false)
                XCTAssertEqual(hey.requests.count, 1, "a \(code) to \(location) is never followed")
                XCTAssertFalse(error?.message.contains("thing.json") ?? true, "the error names nothing of the Location")
            }
        }
    }

    func testFromAPlainHTTPBaseOnThisMachineAHopStaysHTTPOnlyOnThisMachine() async throws {
        let local = mockHey(status(302, nil, [("Location", "http://localhost:3000/moved.json")]), ok("{}"))
        let localClient = try local.client(configure: { $0.baseURL = "http://localhost:3000" })
        try await localClient.execute(localClient.request(.get, "/thing"))
        XCTAssertEqual(local.requests.count, 2, "http to http on this machine is no downgrade")

        let away = mockHey(status(302, nil, [("Location", "http://files.example.com/moved.json")]))
        let awayClient = try away.client(configure: { $0.baseURL = "http://localhost:3000" })
        let error = await assertThrows(HeyError.codeUsage, try await awayClient.execute(awayClient.request(.get, "/thing")))
        XCTAssertTrue(error?.message.contains("must use HTTPS") == true)
        XCTAssertEqual(away.requests.count, 1)
    }

    func testADowngradeOnALaterHopIsRefusedToo() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "https://files.example.com/a.json")]),
            status(307, nil, [("Location", "http://files.example.com/b.json")]),
            ok("{}"))
        let error = await assertThrows(HeyError.codeAPI, try await hey.client().boxes.get(boxId: 7))
        XCTAssertEqual(error?.httpStatus, 307)
        XCTAssertEqual(hey.requests.count, 2, "the first hop stays on https and is followed; the second is not")
    }

    /// A Location carrying a userinfo is never followed, off HEY or on it, written absolute or as
    /// a network-path reference, an empty userinfo included: the 3xx is the answer, and nothing of
    /// the userinfo reaches the error or the hooks.
    func testAHopToALocationCarryingAUserinfoIsTheAnswer() async throws {
        let locations = [
            "https://user:distinctive-secret@files.example.com/boxes.json",
            "https://distinctive-secret@app.hey.com/boxes/all.json",
            "//user:distinctive-secret@files.example.com/boxes.json",
            "https://@files.example.com/boxes.json",
            "https://:@app.hey.com/boxes/all.json",
        ]
        for code in [301, 302, 303, 307, 308] {
            for location in locations {
                let hey = mockHey(status(code, nil, [("Location", location)]), ok("[]"))
                let heard = HeardErrors()
                let error = await assertThrows(HeyError.codeAPI, try await hey.client(hooks: heard).boxes.list())
                XCTAssertEqual(error?.httpStatus, code, "\(code) to \(location)")
                XCTAssertEqual(error?.isRetryable, false)
                XCTAssertEqual(hey.requests.count, 1, "a \(code) to \(location) is never followed")
                let texts = [error?.message ?? "", error?.hint ?? "", String(describing: error as Any), String(reflecting: error as Any)] + heard.texts
                for text in texts {
                    XCTAssertFalse(text.contains("distinctive-secret"), "\(location) leaked into \(text)")
                }
            }
        }
    }

    func testALaterHopToALocationCarryingAUserinfoIsRefusedToo() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "https://files.example.com/a.json")]),
            status(307, nil, [("Location", "https://user:pw@files.example.com/b.json")]),
            ok("{}"))
        let error = await assertThrows(HeyError.codeAPI, try await hey.client().boxes.get(boxId: 7))
        XCTAssertEqual(error?.httpStatus, 307)
        XCTAssertEqual(hey.requests.count, 2, "the first hop is followed; the one carrying a userinfo is not")
        XCTAssertNil(hey.requests[1].url.user)
    }

    /// Off the origin a hop keeps only what any client sends anywhere: a header the caller added,
    /// or one a strategy named in a way no denylist knows, stays behind.
    func testAHopToAnotherOriginKeepsOnlyTheAllowlist() async throws {
        let hey = mockHey(status(302, nil, [("Location", "https://files.example.com/thing.json")]), ok("{}"))
        let client = try hey.client(auth: APIKeyAuth())
        var read = client.request(.get, "/thing")
        read.header("X-Session-Token", "distinctive-secret")
        read.header("X-Trace", "trace-1")
        try await client.execute(read)

        XCTAssertEqual(hey.requests.count, 2)
        XCTAssertEqual(hey.requests[0].header("X-Session-Token"), "distinctive-secret", "the first request carries what the caller added")
        let hop = hey.requests[1]
        XCTAssertEqual(hop.url.host, "files.example.com")
        XCTAssertEqual(Set(hop.headers.names.map { $0.lowercased() }), ["user-agent", "accept"])
        XCTAssertEqual(hop.header("Accept"), "application/json")
        XCTAssertEqual(hop.header("User-Agent"), HeyConfig.defaultUserAgent)
    }

    func testAHopToAnotherOriginThatKeepsTheBodyKeepsItsTypeAlone() async throws {
        let hey = mockHey(status(307, nil, [("Location", "https://files.example.com/thing.json")]), ok("{}"))
        let client = try hey.client()
        var read = client.request(.get, "/thing")
        read.jsonBody(Data(#"{"q":1}"#.utf8))
        read.header("Content-Disposition", "inline")
        try await client.execute(read)

        let hop = hey.requests[1]
        XCTAssertEqual(hop.body, #"{"q":1}"#)
        XCTAssertEqual(Set(hop.headers.names.map { $0.lowercased() }), ["user-agent", "accept", "content-type"])
    }

    /// Once the chain has left the origin it stays left: a hop that comes back to HEY is not
    /// signed, and carries no more than the allowlist.
    func testAHopBackToTheOriginStaysStripped() async throws {
        let hey = mockHey(
            status(302, nil, [("Location", "https://files.example.com/a.json")]),
            status(302, nil, [("Location", "https://files.example.com/b.json")]),
            status(302, nil, [("Location", "https://app.hey.com/c.json")]),
            ok("{}"))
        let client = try hey.client(auth: APIKeyAuth())
        var read = client.request(.get, "/thing")
        read.header("X-Trace", "trace-1")
        try await client.execute(read)

        XCTAssertEqual(hey.requests.count, 4)
        for index in 1...3 {
            XCTAssertEqual(
                Set(hey.requests[index].headers.names.map { $0.lowercased() }), ["user-agent", "accept"], "hop \(index)")
        }
        XCTAssertEqual(hey.requests[3].url.host, "app.hey.com")
    }

    /// A strategy may put its credential under a name the allowlist keeps: what it set still goes
    /// to no other origin, on any hop.
    func testAnAllowlistedHeaderTheStrategySetDoesNotLeaveTheOrigin() async throws {
        struct AllowlistedNames: AuthStrategy {
            func authenticate(_ request: inout HTTPRequest) async throws {
                request.headers.set("User-Agent", "agent/secret")
                request.headers.set("Accept", "application/json; key=secret")
                request.headers.set("Content-Type", "application/json; key=secret")
            }
        }
        let hey = mockHey(
            status(307, nil, [("Location", "https://files.example.com/a")]),
            status(307, nil, [("Location", "https://app.hey.com/b")]),
            ok("{}"))
        let client = try hey.client(auth: AllowlistedNames())
        var read = client.request(.get, "/thing")
        read.jsonBody(Data("{}".utf8))
        try await client.execute(read)

        XCTAssertEqual(hey.requests.count, 3)
        XCTAssertEqual(hey.requests[0].header("User-Agent"), "agent/secret")
        for index in 1...2 {
            XCTAssertEqual(hey.requests[index].headers.names, [], "hop \(index)")
        }
    }
}

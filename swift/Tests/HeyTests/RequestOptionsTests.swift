import Foundation
import XCTest

@testable import Hey

final class RequestOptionsTests: XCTestCase {
    private let once = RequestOptions(noRetry: true)
    private let uncached = RequestOptions(noCache: true)

    func testNoRetrySendsOnceWhatThePolicyWouldResend() async throws {
        let hey = mockHey(status(503), ok("[]"))
        let error = await assertThrows(HeyError.codeAPI, try await hey.client().boxes.list(requestOptions: once))
        XCTAssertEqual(error?.httpStatus, 503)
        XCTAssertEqual(hey.requests.count, 1)

        let resent = mockHey(status(503), ok("[]"))
        _ = try await resent.client().boxes.list()
        XCTAssertEqual(resent.requests.count, 2, "without it the same read is resent")
    }

    func testNoRetryTakesAnIdempotentWriteDownToOneSend() async throws {
        let hey = mockHey(status(503), ok(""))
        await assertThrows(HeyError.codeAPI, try await hey.client().extenzions.delete(accountId: 1, extenzionId: 2, requestOptions: once))
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testNoRetryStillResendsA401ARefreshAnswered() async throws {
        let credentials = ScriptedProvider { provider, _ in
            provider.token = "refreshed"
            return true
        }
        let hey = mockHey(status(401), ok("[]"))
        _ = try await hey.client(auth: BearerAuth(tokenProvider: credentials)).boxes.list(requestOptions: once)
        XCTAssertEqual(hey.requests.count, 2)
        XCTAssertEqual(credentials.refreshes, 1)
    }

    func testNoCacheNeitherConsultsNorFillsTheCache() async throws {
        let tagged = [("ETag", #""v1""#)]
        let hey = mockHey(ok("[]", tagged), ok("[]", tagged), ok("[]", tagged), status(304, nil, tagged))
        let client = try hey.client { $0.enableCache = true }
        _ = try await client.boxes.list(requestOptions: uncached)
        _ = try await client.boxes.list()
        _ = try await client.boxes.list(requestOptions: uncached)
        _ = try await client.boxes.list()
        XCTAssertEqual(hey.requests.map { $0.header("If-None-Match") }, [nil, nil, nil, #""v1""#])
    }

    func testTheOptionsGoWithEveryPageOfTheWalk() async throws {
        let hey = mockHey(ok("[]", [("Link", #"</boxes.json?page=2>; rel="next""#)]), status(503), ok("[]"))
        let client = try hey.client()
        let first = try await client.boxes.list(requestOptions: once)
        await assertThrows(HeyError.codeAPI, try await client.nextPage(first))
        XCTAssertEqual(hey.requests.count, 2)
    }

    func testTheDefaultChangesNothing() {
        XCTAssertEqual(RequestOptions(), RequestOptions(noCache: false, noRetry: false))
    }
}
